terraform {
  required_providers {
    statusiq = {
      source  = "samualfageme/statusiq"
      version = "~> 0.1"
    }
  }
}

# Credentials are best supplied through the environment:
#   export STATUSIQ_CLIENT_ID=1000.XXXX
#   export STATUSIQ_CLIENT_SECRET=xxxx
#   export STATUSIQ_REFRESH_TOKEN=1000.xxxx.xxxx
provider "statusiq" {
  data_center = "eu" # us (default), eu, in, au or cn
}
