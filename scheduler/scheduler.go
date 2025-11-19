package scheduler

import (
	"fmt"
	"log"
	"time"

	"iot-backend-cursor/database"
	"iot-backend-cursor/models"
	"iot-backend-cursor/mqtt"

	"github.com/robfig/cron/v3"
)

var Cron *cron.Cron

func InitScheduler() {
	Cron = cron.New(cron.WithSeconds())
	
	// Run every minute
	Cron.AddFunc("0 * * * * *", checkSchedules)
	
	Cron.Start()
	log.Println("Scheduler started")
}

func checkSchedules() {
	now := time.Now()
	currentDay := now.Weekday().String()[:3] // Mon, Tue, etc.
	currentTime := now.Format("15:04")
	currentHour := now.Hour()
	currentMinute := now.Minute()

	log.Printf("Checking schedules at %s %s", currentDay, currentTime)

	// Check feeder schedules
	checkFeederSchedules(currentDay, currentTime)

	// Check UV schedules
	checkUVSchedules(currentDay, currentHour, currentMinute)
}

func checkFeederSchedules(dayName, timeStr string) {
	var schedules []models.PakanSchedule
	if err := database.DB.Where("day_name = ? AND time = ? AND is_active = ?", dayName, timeStr, true).Find(&schedules).Error; err != nil {
		log.Printf("Error checking feeder schedules: %v", err)
		return
	}

	for _, schedule := range schedules {
		// Check if we already processed this schedule today (within the last minute)
		now := time.Now()
		oneMinuteAgo := now.Add(-1 * time.Minute)
		
		var existingAction models.ActionHistory
		err := database.DB.Where("device_type = ? AND trigger_source = ? AND status IN ?",
			"FEEDER", "SCHEDULE", []string{"PENDING", "RUNNING", "SUCCESS"}).
			Where("start_time >= ? AND start_time <= ?", oneMinuteAgo, now).
			First(&existingAction).Error

		if err == nil {
			log.Printf("Feeder schedule already processed at %s", timeStr)
			continue
		}

		// Create action history
		action := models.ActionHistory{
			DeviceType:    "FEEDER",
			TriggerSource: "SCHEDULE",
			StartTime:     time.Now(),
			Status:        "PENDING",
			Value:         schedule.AmountGram,
		}

		if err := database.DB.Create(&action).Error; err != nil {
			log.Printf("Error creating feeder action: %v", err)
			continue
		}

		// Publish MQTT command
		if err := mqtt.PublishFeederCommand(1); err != nil {
			log.Printf("Error publishing feeder command: %v", err)
			action.Status = "FAILED"
			database.DB.Save(&action)
			continue
		}

		action.Status = "RUNNING"
		database.DB.Save(&action)
		log.Printf("Triggered feeder schedule: Day=%s, Time=%s, Amount=%dg", schedule.DayName, schedule.Time, schedule.AmountGram)
	}
}

func checkUVSchedules(dayName string, currentHour, currentMinute int) {
	var schedules []models.UVSchedule
	if err := database.DB.Where("day_name = ? AND is_active = ?", dayName, true).Find(&schedules).Error; err != nil {
		log.Printf("Error checking UV schedules: %v", err)
		return
	}

	// Check if there's a running manual UV (override)
	var manualUV models.ActionHistory
	hasManualUV := database.DB.Where("device_type = ? AND trigger_source = ? AND status = ?", "UV", "MANUAL", "RUNNING").
		Order("start_time DESC").
		First(&manualUV).Error == nil

	if hasManualUV {
		// Check if manual UV has ended
		if manualUV.EndTime != nil && time.Now().After(*manualUV.EndTime) {
			// Manual UV ended, mark as success
			manualUV.Status = "SUCCESS"
			database.DB.Save(&manualUV)
			hasManualUV = false
		} else {
			log.Printf("Manual UV is active, skipping schedule check")
			return
		}
	}

	for _, schedule := range schedules {
		startHour, startMin, err := parseTime(schedule.StartTime)
		if err != nil {
			log.Printf("Error parsing start time: %v", err)
			continue
		}

		endHour, endMin, err := parseTime(schedule.EndTime)
		if err != nil {
			log.Printf("Error parsing end time: %v", err)
			continue
		}

		// Check if current time is within schedule range
		isWithinRange := false
		currentTimeMinutes := currentHour*60 + currentMinute
		startTimeMinutes := startHour*60 + startMin
		endTimeMinutes := endHour*60 + endMin

		if startTimeMinutes < endTimeMinutes {
			// Normal case: start < end (e.g., 20:00 - 04:00 next day)
			isWithinRange = currentTimeMinutes >= startTimeMinutes && currentTimeMinutes < endTimeMinutes
		} else {
			// Overnight case: start > end (e.g., 20:00 - 04:00)
			isWithinRange = currentTimeMinutes >= startTimeMinutes || currentTimeMinutes < endTimeMinutes
		}

		if isWithinRange {
			// Check if UV is already ON from schedule
			var uvStatus models.DeviceStatus
			if err := database.DB.Where("device_type = ?", "UV").First(&uvStatus).Error; err == nil {
				if uvStatus.Status == "ON" {
					// Check if it's from a schedule (not manual)
					var runningSchedule models.ActionHistory
					if database.DB.Where("device_type = ? AND trigger_source = ? AND status = ?", "UV", "SCHEDULE", "RUNNING").
						Order("start_time DESC").
						First(&runningSchedule).Error == nil {
						log.Printf("UV already ON from schedule")
						continue
					}
				}
			}

			// Create action history
			action := models.ActionHistory{
				DeviceType:    "UV",
				TriggerSource: "SCHEDULE",
				StartTime:     time.Now(),
				Status:        "RUNNING",
				Value:         0, // 0 means follow schedule
			}

			// Calculate end time
			var endTime time.Time
			if startTimeMinutes < endTimeMinutes {
				endTime = time.Now().Add(time.Duration(endTimeMinutes-currentTimeMinutes) * time.Minute)
			} else {
				// Overnight case
				if currentTimeMinutes >= startTimeMinutes {
					// We're in the first part (before midnight)
					minutesUntilMidnight := (24*60 - currentTimeMinutes)
					endTime = time.Now().Add(time.Duration(minutesUntilMidnight+endTimeMinutes) * time.Minute)
				} else {
					// We're in the second part (after midnight)
					endTime = time.Now().Add(time.Duration(endTimeMinutes-currentTimeMinutes) * time.Minute)
				}
			}
			action.EndTime = &endTime

			if err := database.DB.Create(&action).Error; err != nil {
				log.Printf("Error creating UV action: %v", err)
				continue
			}

			// Publish MQTT command (duration 0 means follow schedule)
			if err := mqtt.PublishUVCommand("ON", 0); err != nil {
				log.Printf("Error publishing UV command: %v", err)
				action.Status = "FAILED"
				database.DB.Save(&action)
				continue
			}

			log.Printf("Triggered UV schedule: Day=%s, Start=%s, End=%s", schedule.DayName, schedule.StartTime, schedule.EndTime)
		} else {
			// Check if we need to turn OFF UV (outside schedule range)
			var uvStatus models.DeviceStatus
			if err := database.DB.Where("device_type = ?", "UV").First(&uvStatus).Error; err == nil {
				if uvStatus.Status == "ON" {
					// Check if it's from a schedule
					var runningSchedule models.ActionHistory
					if database.DB.Where("device_type = ? AND trigger_source = ? AND status = ?", "UV", "SCHEDULE", "RUNNING").
						Order("start_time DESC").
						First(&runningSchedule).Error == nil {
						// Turn OFF UV
						if err := mqtt.PublishUVCommand("OFF", 0); err != nil {
							log.Printf("Error turning OFF UV: %v", err)
						} else {
							runningSchedule.Status = "SUCCESS"
							now := time.Now()
							runningSchedule.EndTime = &now
							database.DB.Save(&runningSchedule)
							log.Printf("Turned OFF UV (outside schedule)")
						}
					}
				}
			}
		}
	}
}

func parseTime(timeStr string) (hour, minute int, err error) {
	_, err = fmt.Sscanf(timeStr, "%d:%d", &hour, &minute)
	return
}

