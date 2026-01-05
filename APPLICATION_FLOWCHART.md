# Application Flowchart - IoT Aquarium Backend

Dokumen ini menjelaskan alur kerja aplikasi IoT Aquarium Backend dan integrasinya dengan MQTT.

## 1. Alur Startup Aplikasi

```mermaid
flowchart TD
    A[Start Application] --> B[Load Configuration]
    B --> C[Initialize Database]
    C --> D{Demo Mode?}
    D -->|Yes| E[Init Mock MQTT]
    D -->|No| F[Init Real MQTT Client]
    E --> G[Initialize Scheduler]
    F --> G
    G --> H[Setup HTTP Routes]
    H --> I[Start HTTP Server]
    I --> J[Application Running]
    
    style A fill:#90EE90
    style J fill:#87CEEB
    style E fill:#FFD700
    style F fill:#FF6347
```

## 2. Alur Koneksi MQTT

```mermaid
flowchart TD
    A[InitMQTT] --> B[Configure MQTT Options]
    B --> C{TLS Required?}
    C -->|Port 8883| D[Enable TLS Config]
    C -->|Other Port| E[Standard Connection]
    D --> F[Create MQTT Client]
    E --> F
    F --> G[Connect to Broker]
    G --> H{Connection OK?}
    H -->|Success| I[Subscribe to Topics]
    H -->|Failed| J[Log Error & Exit]
    
    I --> K[aquarium/feeder/status]
    I --> L[aquarium/uv/status]
    I --> M[aquarium/device/report]
    I --> N[aquarium/sensor/dht]
    
    K --> O[Ready to Receive Messages]
    L --> O
    M --> O
    N --> O
    
    style A fill:#90EE90
    style O fill:#87CEEB
    style J fill:#FF6347
```

## 3. Alur Penerimaan MQTT Messages

```mermaid
flowchart TD
    A[MQTT Message Received] --> B{Topic Router}
    
    B -->|aquarium/feeder/status| C[handleFeederStatus]
    B -->|aquarium/uv/status| D[handleUVStatus]
    B -->|aquarium/device/report| E[handleDeviceReport]
    B -->|aquarium/sensor/dht| F[handleSensorData]
    
    C --> C1[Parse JSON Payload]
    C1 --> C2[Update Device Status DB]
    C2 --> C3[Save Timestamp]
    
    D --> D1[Parse JSON Payload]
    D1 --> D2[Log UV Status]
    D2 --> D3[Monitor Only]
    
    E --> E1[Parse JSON Payload]
    E1 --> E2{Result Type?}
    E2 -->|FEED| E3[Update Stock in DB]
    E2 -->|UV| E4[Update UV History]
    E3 --> E5[Update Action History]
    E4 --> E5
    E5 --> E6[Set Status: SUCCESS/FAILED]
    
    F --> F1[Parse JSON Payload]
    F1 --> F2[Save to History DB]
    F2 --> F3[Record Temp & Humidity]
    
    style A fill:#FFD700
    style C3 fill:#87CEEB
    style D3 fill:#87CEEB
    style E6 fill:#87CEEB
    style F3 fill:#87CEEB
```

## 4. Alur Scheduler (Cron Jobs)

```mermaid
flowchart TD
    A[Scheduler Started] --> B[Job 1: Every Minute]
    A --> C[Job 2: Every 10 Seconds]
    
    B --> D[checkSchedules]
    D --> E[Get Current Day & Time]
    E --> F[Check Feeder Schedules]
    E --> G[Check UV Schedules]
    
    F --> F1{Schedule Match?}
    F1 -->|Yes| F2[Create Action History]
    F2 --> F3[Calculate Doses]
    F3 --> F4[Publish MQTT Command]
    F4 --> F5[Topic: aquarium/feeder/command]
    F5 --> F6[Status: RUNNING]
    F1 -->|No| F7[Wait Next Cycle]
    
    G --> G1{Schedule Match?}
    G1 -->|Yes| G2[Create Action History]
    G2 --> G3[Calculate Duration]
    G3 --> G4[Publish MQTT Command]
    G4 --> G5[Topic: aquarium/uv/command]
    G5 --> G6[Status: RUNNING]
    G1 -->|No| G7[Wait Next Cycle]
    
    C --> H[checkManualUVExpiration]
    H --> I[Check Active Manual UV]
    I --> J{Expired?}
    J -->|Yes| K[Publish UV OFF Command]
    J -->|No| L[Continue Monitoring]
    K --> M[Update Action History]
    
    style A fill:#90EE90
    style F4 fill:#FF6347
    style F5 fill:#FFD700
    style G4 fill:#FF6347
    style G5 fill:#FFD700
    style K fill:#FF6347
```

## 5. Alur HTTP Request - Manual Feeding

```mermaid
flowchart TD
    A[HTTP POST /api/feeder/manual] --> B[Parse Request Body]
    B --> C{Valid Amount?}
    C -->|No| D[Return 400 Error]
    C -->|Yes| E[Check Stock Availability]
    E --> F{Enough Stock?}
    F -->|No| G[Return 400 Error]
    F -->|Yes| H[Create Action History]
    H --> I[Status: PENDING]
    I --> J[Calculate Doses]
    J --> K[Publish MQTT Command]
    K --> L[Topic: aquarium/feeder/command]
    L --> M[Payload: action=FEED, dose=X]
    M --> N[Update Status: RUNNING]
    N --> O[Return 200 Success]
    
    O --> P[Wait for ESP32 Response]
    P --> Q[Receive: aquarium/device/report]
    Q --> R{Result?}
    R -->|SUCCESS| S[Update Stock]
    R -->|FAILED| T[No Stock Update]
    S --> U[Update Action: SUCCESS]
    T --> V[Update Action: FAILED]
    
    style A fill:#90EE90
    style K fill:#FF6347
    style L fill:#FFD700
    style O fill:#87CEEB
    style U fill:#90EE90
    style V fill:#FF6347
```

## 6. Alur HTTP Request - Manual UV Control

```mermaid
flowchart TD
    A[HTTP POST /api/uv/manual] --> B[Parse Request Body]
    B --> C{Valid State & Duration?}
    C -->|No| D[Return 400 Error]
    C -->|Yes| E[Create Action History]
    E --> F[Calculate End Time]
    F --> G[Publish MQTT Command]
    G --> H[Topic: aquarium/uv/command]
    H --> I[Payload: state=ON/OFF, duration_sec=X]
    I --> J[Update Status: RUNNING]
    J --> K[Return 200 Success]
    
    K --> L[Scheduler Monitors]
    L --> M{Duration Expired?}
    M -->|Yes| N[Publish UV OFF]
    M -->|No| O[Continue Running]
    N --> P[Update Action: SUCCESS]
    
    style A fill:#90EE90
    style G fill:#FF6347
    style H fill:#FFD700
    style K fill:#87CEEB
    style P fill:#90EE90
```

## 7. Alur Sensor Data Collection

```mermaid
flowchart TD
    A[ESP32 Reads DHT Sensor] --> B[Measure Temperature]
    B --> C[Measure Humidity]
    C --> D[Get RTC Time]
    D --> E[Create JSON Payload]
    E --> F[Publish MQTT]
    F --> G[Topic: aquarium/sensor/dht]
    G --> H[Backend Receives Message]
    H --> I[Parse JSON Data]
    I --> J[Save to History Database]
    J --> K[Record with Timestamp]
    K --> L[Data Available via API]
    
    style A fill:#FFD700
    style F fill:#FF6347
    style G fill:#FFD700
    style L fill:#87CEEB
```

## 8. Diagram Interaksi Lengkap - Backend ↔ ESP32

```mermaid
sequenceDiagram
    participant S as Scheduler
    participant B as Backend
    participant M as MQTT Broker
    participant E as ESP32
    participant D as Database
    
    Note over B: Application Startup
    B->>D: Initialize DB Connection
    B->>M: Connect to MQTT Broker
    M-->>B: Connection Success
    B->>M: Subscribe to Topics
    B->>S: Start Scheduler
    
    Note over S: Every Minute Check
    S->>D: Check Active Schedules
    S->>B: Trigger Feed Schedule
    B->>D: Create Action History (PENDING)
    B->>M: Publish aquarium/feeder/command
    M->>E: Forward Command
    E->>E: Execute Feed Action
    E->>M: Publish aquarium/feeder/status (DISPENSING)
    M->>B: Forward Status
    B->>D: Update Device Status
    E->>E: Complete Feeding
    E->>M: Publish aquarium/device/report (SUCCESS)
    M->>B: Forward Report
    B->>D: Update Action History (SUCCESS)
    B->>D: Decrease Stock Amount
    
    Note over E: Periodic Sensor Reading
    E->>E: Read DHT22 Sensor
    E->>M: Publish aquarium/sensor/dht
    M->>B: Forward Sensor Data
    B->>D: Save to History
    
    Note over B: Manual UV Control
    B->>D: Create Action History (PENDING)
    B->>M: Publish aquarium/uv/command (ON)
    M->>E: Forward Command
    E->>E: Turn ON UV Light
    E->>M: Publish aquarium/uv/status (ON)
    M->>B: Forward Status
    
    Note over S: Check UV Expiration
    S->>D: Check Active Manual UV
    S->>B: Trigger UV OFF (Expired)
    B->>M: Publish aquarium/uv/command (OFF)
    M->>E: Forward Command
    E->>E: Turn OFF UV Light
    E->>M: Publish aquarium/device/report (SUCCESS)
    M->>B: Forward Report
    B->>D: Update Action History (SUCCESS)
```

## 9. Struktur Topic MQTT

### Subscribe Topics (Backend menerima dari ESP32)
| Topic | Payload | Deskripsi |
|-------|---------|-----------|
| `aquarium/feeder/status` | `{"status": "IDLE\|DISPENSING"}` | Status real-time feeder |
| `aquarium/uv/status` | `{"state": "ON\|OFF", "remaining": int}` | Status real-time UV light |
| `aquarium/device/report` | `{"result": "SUCCESS\|FAILED", "type": "FEED\|UV", "feed_gram": int}` | Laporan hasil eksekusi perintah |
| `aquarium/sensor/dht` | `{"temp": float, "hum": float, "rtc_time": string}` | Data sensor suhu & kelembaban |

### Publish Topics (Backend mengirim ke ESP32)
| Topic | Payload | Deskripsi |
|-------|---------|-----------|
| `aquarium/feeder/command` | `{"action": "FEED", "dose": int}` | Perintah pemberian pakan |
| `aquarium/uv/command` | `{"state": "ON\|OFF", "duration_sec": int}` | Perintah kontrol UV light |

## 10. Kesimpulan

Aplikasi ini menggunakan arsitektur **event-driven** dengan komponen utama:

1. **HTTP Server (Gin)**: Menerima request dari client (web/mobile)
2. **MQTT Client**: Komunikasi real-time dengan perangkat ESP32
3. **Scheduler (Cron)**: Otomasi jadwal pemberian pakan dan UV
4. **Database (MongoDB)**: Penyimpanan data history, schedule, dan stock
5. **Message Handler**: Memproses pesan MQTT yang diterima

Alur komunikasi bersifat **asynchronous** dimana:
- Backend mengirim perintah via MQTT → ESP32 mengeksekusi → ESP32 mengirim report balik
- Scheduler berjalan independen untuk trigger otomatis
- Sensor data dikirim secara periodik dari ESP32 ke backend
