variable "settings" {
  type = list(object({
    name   = string
    nested = object({ dropped = bool })
  }))
}
