# awair-exporter

Prometheus exporter for [Awair](https://www.getawair.com/) devices via the [local API](https://support.getawair.com/hc/en-us/articles/360049221014-Awair-Element-Local-API-Feature).

Metric names match [barrucadu/prometheus-awair-exporter](https://github.com/barrucadu/prometheus-awair-exporter). Unlike that exporter, sensors are probed on each scrape: if a device is unreachable, only `awair_up` is reported (as `0`) and the other series are omitted so Grafana does not keep showing stale last-known values.

```
go run . -sensors=living-room:192.168.1.100
```

```
# HELP awair_abs_humid Absolute humidity (g/m^3)
# TYPE awair_abs_humid gauge
awair_abs_humid{sensor="living-room"} 8.1
# HELP awair_co2 CO2 level (ppm)
# TYPE awair_co2 gauge
awair_co2{sensor="living-room"} 650
# HELP awair_co2_est Estimated CO2 level (ppm)
# TYPE awair_co2_est gauge
awair_co2_est{sensor="living-room"} 640
# HELP awair_co2_est_baseline Estimated CO2 baseline
# TYPE awair_co2_est_baseline gauge
awair_co2_est_baseline{sensor="living-room"} 400
# HELP awair_dew_point Dew point (C)
# TYPE awair_dew_point gauge
awair_dew_point{sensor="living-room"} 10.5
# HELP awair_humid Relative humidity (%)
# TYPE awair_humid gauge
awair_humid{sensor="living-room"} 45
# HELP awair_pm10_est Estimated PM10 (ug/m^3)
# TYPE awair_pm10_est gauge
awair_pm10_est{sensor="living-room"} 7
# HELP awair_pm25 Particulate matter (ug/m^3)
# TYPE awair_pm25 gauge
awair_pm25{sensor="living-room"} 5
# HELP awair_score Awair score (%)
# TYPE awair_score gauge
awair_score{sensor="living-room"} 91
# HELP awair_temp Temperature (C)
# TYPE awair_temp gauge
awair_temp{sensor="living-room"} 21.2
# HELP awair_up Indicates if the Awair sensor is reachable
# TYPE awair_up gauge
awair_up{sensor="living-room"} 1
# HELP awair_voc Volatile organic compounds (ppb)
# TYPE awair_voc gauge
awair_voc{sensor="living-room"} 120
# HELP awair_voc_baseline VOC baseline
# TYPE awair_voc_baseline gauge
awair_voc_baseline{sensor="living-room"} 100
# HELP awair_voc_ethanol_raw VOC ethanol raw sensor reading
# TYPE awair_voc_ethanol_raw gauge
awair_voc_ethanol_raw{sensor="living-room"} 60
# HELP awair_voc_h2_raw VOC H2 raw sensor reading
# TYPE awair_voc_h2_raw gauge
awair_voc_h2_raw{sensor="living-room"} 50
```
