# Protocol Documentation
<a name="top"></a>

## Table of Contents

- [iotflow/device/v1/device.proto](#iotflow_device_v1_device-proto)
    - [Device](#iotflow-device-v1-Device)
    - [DoorState](#iotflow-device-v1-DoorState)
    - [GetDeviceRequest](#iotflow-device-v1-GetDeviceRequest)
    - [GetDeviceResponse](#iotflow-device-v1-GetDeviceResponse)
    - [ListDevicesRequest](#iotflow-device-v1-ListDevicesRequest)
    - [ListDevicesResponse](#iotflow-device-v1-ListDevicesResponse)
    - [MotionState](#iotflow-device-v1-MotionState)
    - [PowerMeterState](#iotflow-device-v1-PowerMeterState)
    - [SendCommandRequest](#iotflow-device-v1-SendCommandRequest)
    - [SendCommandResponse](#iotflow-device-v1-SendCommandResponse)
    - [SetPower](#iotflow-device-v1-SetPower)
    - [TemperatureHumidityState](#iotflow-device-v1-TemperatureHumidityState)
  
    - [CommandStatus](#iotflow-device-v1-CommandStatus)
    - [DeviceType](#iotflow-device-v1-DeviceType)
    - [DoorPosition](#iotflow-device-v1-DoorPosition)
  
    - [DeviceService](#iotflow-device-v1-DeviceService)
  
- [Scalar Value Types](#scalar-value-types)



<a name="iotflow_device_v1_device-proto"></a>
<p align="right"><a href="#top">Top</a></p>

## iotflow/device/v1/device.proto



<a name="iotflow-device-v1-Device"></a>

### Device
The digital twin of one device: its latest known reading.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| device_id | [string](#string) |  |  |
| device_type | [DeviceType](#iotflow-device-v1-DeviceType) |  |  |
| recorded_at | [google.protobuf.Timestamp](#google-protobuf-Timestamp) |  | When the device took the reading. |
| received_at | [google.protobuf.Timestamp](#google-protobuf-Timestamp) |  | When the gateway received the reading. |
| temperature_humidity | [TemperatureHumidityState](#iotflow-device-v1-TemperatureHumidityState) |  |  |
| motion | [MotionState](#iotflow-device-v1-MotionState) |  |  |
| door | [DoorState](#iotflow-device-v1-DoorState) |  |  |
| power_meter | [PowerMeterState](#iotflow-device-v1-PowerMeterState) |  |  |






<a name="iotflow-device-v1-DoorState"></a>

### DoorState
Reading of a door sensor.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| position | [DoorPosition](#iotflow-device-v1-DoorPosition) |  |  |






<a name="iotflow-device-v1-GetDeviceRequest"></a>

### GetDeviceRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| device_id | [string](#string) |  |  |






<a name="iotflow-device-v1-GetDeviceResponse"></a>

### GetDeviceResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| device | [Device](#iotflow-device-v1-Device) |  |  |






<a name="iotflow-device-v1-ListDevicesRequest"></a>

### ListDevicesRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| page_size | [int32](#int32) |  | Maximum number of devices to return: 50 when unset, at most 500. |
| page_token | [string](#string) |  | next_page_token of the previous response, to get the next page. |






<a name="iotflow-device-v1-ListDevicesResponse"></a>

### ListDevicesResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| devices | [Device](#iotflow-device-v1-Device) | repeated |  |
| next_page_token | [string](#string) |  | Pass as page_token to get the next page. Empty on the last page. |






<a name="iotflow-device-v1-MotionState"></a>

### MotionState
Reading of a motion sensor.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| detected | [bool](#bool) |  |  |






<a name="iotflow-device-v1-PowerMeterState"></a>

### PowerMeterState
Reading of a power meter.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| voltage | [double](#double) |  | Volts. |
| current | [double](#double) |  | Amperes. |
| watts | [double](#double) |  | Watts. |






<a name="iotflow-device-v1-SendCommandRequest"></a>

### SendCommandRequest



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| device_id | [string](#string) |  |  |
| set_power | [SetPower](#iotflow-device-v1-SetPower) |  |  |






<a name="iotflow-device-v1-SendCommandResponse"></a>

### SendCommandResponse



| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| command_id | [string](#string) |  | ID of the command sent, also found in the logs of the gateway and the device. |
| status | [CommandStatus](#iotflow-device-v1-CommandStatus) |  |  |
| message | [string](#string) |  | The device&#39;s explanation, usually set only when status is COMMAND_STATUS_FAILED. |
| responded_at | [google.protobuf.Timestamp](#google-protobuf-Timestamp) |  | When the device answered. |






<a name="iotflow-device-v1-SetPower"></a>

### SetPower
Switches a device on or off. Accepted by every device type.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| on | [bool](#bool) |  |  |






<a name="iotflow-device-v1-TemperatureHumidityState"></a>

### TemperatureHumidityState
Reading of a temperature and humidity sensor.


| Field | Type | Label | Description |
| ----- | ---- | ----- | ----------- |
| temperature | [double](#double) |  | Degrees Celsius. |
| humidity | [double](#double) |  | Relative humidity, 0 to 100. |





 


<a name="iotflow-device-v1-CommandStatus"></a>

### CommandStatus
How a device answered a command.

| Name | Number | Description |
| ---- | ------ | ----------- |
| COMMAND_STATUS_UNSPECIFIED | 0 |  |
| COMMAND_STATUS_SUCCEEDED | 1 |  |
| COMMAND_STATUS_FAILED | 2 |  |



<a name="iotflow-device-v1-DeviceType"></a>

### DeviceType
The kind of device, which decides the shape of its state and the commands it accepts.

| Name | Number | Description |
| ---- | ------ | ----------- |
| DEVICE_TYPE_UNSPECIFIED | 0 |  |
| DEVICE_TYPE_TEMPERATURE_HUMIDITY | 1 |  |
| DEVICE_TYPE_MOTION | 2 |  |
| DEVICE_TYPE_DOOR | 3 |  |
| DEVICE_TYPE_POWER_METER | 4 |  |



<a name="iotflow-device-v1-DoorPosition"></a>

### DoorPosition
Position of a door.

| Name | Number | Description |
| ---- | ------ | ----------- |
| DOOR_POSITION_UNSPECIFIED | 0 |  |
| DOOR_POSITION_OPEN | 1 |  |
| DOOR_POSITION_CLOSED | 2 |  |


 

 


<a name="iotflow-device-v1-DeviceService"></a>

### DeviceService
Serves the digital twin of every device, and sends commands to devices.

A device appears once the service has received telemetry from it. Its twin holds the newest reading by
recorded time, so a late or repeated reading never replaces a newer one.

| Method Name | Request Type | Response Type | Description |
| ----------- | ------------ | ------------- | ------------|
| ListDevices | [ListDevicesRequest](#iotflow-device-v1-ListDevicesRequest) | [ListDevicesResponse](#iotflow-device-v1-ListDevicesResponse) | Lists devices with their latest known state, ordered by device ID. |
| GetDevice | [GetDeviceRequest](#iotflow-device-v1-GetDeviceRequest) | [GetDeviceResponse](#iotflow-device-v1-GetDeviceResponse) | Returns one device with its latest known state.

Errors: NOT_FOUND if no telemetry has been received from the device. |
| SendCommand | [SendCommandRequest](#iotflow-device-v1-SendCommandRequest) | [SendCommandResponse](#iotflow-device-v1-SendCommandResponse) | Sends a command to a device and waits for its answer.

Errors: NOT_FOUND for an unknown device, INVALID_ARGUMENT if no command is set, DEADLINE_EXCEEDED if the device does not answer within the service&#39;s command timeout or the caller&#39;s deadline, whichever is sooner. A device that answers with a failure is not an error: the response has status COMMAND_STATUS_FAILED. |

 



## Scalar Value Types

| .proto Type | Notes | C++ | Java | Python | Go | C# | PHP | Ruby |
| ----------- | ----- | --- | ---- | ------ | -- | -- | --- | ---- |
| <a name="double" /> double |  | double | double | float | float64 | double | float | Float |
| <a name="float" /> float |  | float | float | float | float32 | float | float | Float |
| <a name="int32" /> int32 | Uses variable-length encoding. Inefficient for encoding negative numbers – if your field is likely to have negative values, use sint32 instead. | int32 | int | int | int32 | int | integer | Bignum or Fixnum (as required) |
| <a name="int64" /> int64 | Uses variable-length encoding. Inefficient for encoding negative numbers – if your field is likely to have negative values, use sint64 instead. | int64 | long | int/long | int64 | long | integer/string | Bignum |
| <a name="uint32" /> uint32 | Uses variable-length encoding. | uint32 | int | int/long | uint32 | uint | integer | Bignum or Fixnum (as required) |
| <a name="uint64" /> uint64 | Uses variable-length encoding. | uint64 | long | int/long | uint64 | ulong | integer/string | Bignum or Fixnum (as required) |
| <a name="sint32" /> sint32 | Uses variable-length encoding. Signed int value. These more efficiently encode negative numbers than regular int32s. | int32 | int | int | int32 | int | integer | Bignum or Fixnum (as required) |
| <a name="sint64" /> sint64 | Uses variable-length encoding. Signed int value. These more efficiently encode negative numbers than regular int64s. | int64 | long | int/long | int64 | long | integer/string | Bignum |
| <a name="fixed32" /> fixed32 | Always four bytes. More efficient than uint32 if values are often greater than 2^28. | uint32 | int | int | uint32 | uint | integer | Bignum or Fixnum (as required) |
| <a name="fixed64" /> fixed64 | Always eight bytes. More efficient than uint64 if values are often greater than 2^56. | uint64 | long | int/long | uint64 | ulong | integer/string | Bignum |
| <a name="sfixed32" /> sfixed32 | Always four bytes. | int32 | int | int | int32 | int | integer | Bignum or Fixnum (as required) |
| <a name="sfixed64" /> sfixed64 | Always eight bytes. | int64 | long | int/long | int64 | long | integer/string | Bignum |
| <a name="bool" /> bool |  | bool | boolean | boolean | bool | bool | boolean | TrueClass/FalseClass |
| <a name="string" /> string | A string must always contain UTF-8 encoded or 7-bit ASCII text. | string | String | str/unicode | string | string | string | String (UTF-8) |
| <a name="bytes" /> bytes | May contain any arbitrary sequence of bytes. | string | ByteString | str | []byte | ByteString | string | String (ASCII-8BIT) |

