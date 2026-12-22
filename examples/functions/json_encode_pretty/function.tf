# Writes a settings file that people read and review in pull requests.
locals {
  # {
  #   "name": "app",
  #   "replicas": 3,
  #   "tags": [
  #     "web",
  #     "blue"
  #   ]
  # }
  settings_json = provider::swiss-knife::json_encode_pretty({
    name     = "app"
    replicas = 3
    tags     = ["web", "blue"]
  })
}

resource "local_file" "settings" {
  filename = "${path.module}/settings.json"
  # The output does not end with a newline, so add one for the file.
  content = "${local.settings_json}\n"
}
