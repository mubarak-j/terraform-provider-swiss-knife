locals {
  # Drops the last item, here the file name: "configs/prod"
  parent_dir = join("/", provider::swiss-knife::slice(split("/", "configs/prod/app.yaml"), { end = -1 }))

  # Every second item: [1, 3, 5, 7, 9]
  odd = provider::swiss-knife::slice(range(1, 11), { step = 2 })

  # The last three items, or all of them if the list is shorter: ["b", "c", "d"]
  last_three = provider::swiss-knife::slice(["a", "b", "c", "d"], { start = -3 })
}
