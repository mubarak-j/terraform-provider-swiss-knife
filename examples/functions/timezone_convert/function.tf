# Runs a nightly backup at 02:00 Denver time. The backup service takes UTC,
# and the UTC hour changes with daylight saving time.
locals {
  # "2026-07-01T02:00:00-06:00" in summer, "2026-01-15T02:00:00-07:00" in winter
  backup_local = provider::swiss-knife::timezone_convert("${var.backup_date}T02:00:00", "America/Denver")

  # "2026-07-01T08:00:00Z" in summer, "2026-01-15T09:00:00Z" in winter
  backup_utc = provider::swiss-knife::timezone_convert(local.backup_local, "UTC")
}

output "backup_cron" {
  # "cron(0 8 * * ? *)" in summer
  value = "cron(${formatdate("m h", local.backup_utc)} * * ? *)"
}

output "tokyo_time" {
  # "2026-07-01T17:00:00+09:00"
  value = provider::swiss-knife::timezone_convert("2026-07-01T08:00:00Z", "Asia/Tokyo")
}
