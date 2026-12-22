locals {
  # A GitHub Actions workflow. yamldecode reads the "on" key as a boolean, so it becomes "true".
  workflow = provider::swiss-knife::yaml12_decode(<<-EOT
    name: ci
    on:
      push:
        branches: [main]
      pull_request:
    jobs:
      test:
        runs-on: ubuntu-latest
        steps:
          - uses: actions/checkout@v4
          - run: make test
    EOT
  )

  # ["pull_request", "push"]. yamldecode gives an error, because the workflow has no "on" key.
  triggers = keys(local.workflow.on)

  # A Docker Compose file with a merge key (<<). yamldecode returns false for NO and true for on.
  compose = provider::swiss-knife::yaml12_decode(<<-EOT
    x-defaults: &defaults
      restart: unless-stopped
      environment:
        COUNTRY: NO
        FEATURE_FLAG: on
    services:
      web:
        <<: *defaults
        image: nginx:1.27
        ports: ["8080:80"]
    EOT
  )

  # { COUNTRY = "NO", FEATURE_FLAG = "on" }
  web_environment = local.compose.services.web.environment
}
