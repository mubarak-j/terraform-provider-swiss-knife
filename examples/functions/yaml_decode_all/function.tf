# Creates one kubernetes_manifest for each document in a multi-document file.
resource "kubernetes_manifest" "crd" {
  for_each = {
    for m in provider::swiss-knife::yaml_decode_all(file("${path.module}/crds.yaml")) :
    "${m.kind}/${m.metadata.name}" => m
  }

  manifest = each.value
}
