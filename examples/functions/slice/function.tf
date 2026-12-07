locals {
  arn = "arn:aws:secretsmanager:us-east-1:123456789012:secret:path/to/app-AbCdEf"

  # Drops the random suffix: "arn:aws:secretsmanager:us-east-1:123456789012:secret:path/to/app-??????"
  secret_pattern = join("-", concat(provider::swiss-knife::slice(split("-", local.arn), { end = -1 }), ["??????"]))

  # Every second item: [1, 3, 5, 7, 9]
  odd = provider::swiss-knife::slice(range(1, 11), { step = 2 })

  # The last three items, or all of them if the list is shorter: ["b", "c", "d"]
  last_three = provider::swiss-knife::slice(["a", "b", "c", "d"], { start = -3 })
}
