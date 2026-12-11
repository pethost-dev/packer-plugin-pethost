The Pethost plugin for Packer deploys the images you build to [Pethost](https://pethost.dev/),
hosting for Docker Compose projects: web apps, APIs, bots and databases, where a web app gets an
HTTPS address of its own. After Packer's `docker` builder has built an image and `docker-tag` and
`docker-push` have pushed it, the `pethost` post-processor makes it the new version of a project
on Pethost, waits for the deploy and prints the project's address.

The plugin calls the Pethost API with an API token of your account: see the
[Pethost API reference](https://pethost.dev/docs/api/).

### Installation

To install this plugin, copy and paste this code into your Packer configuration, then run
[`packer init`](https://developer.hashicorp.com/packer/docs/commands/init).

```hcl
packer {
  required_plugins {
    pethost = {
      source  = "github.com/pethost-dev/pethost"
      version = ">= 0.1.0"
    }
  }
}
```

Alternatively, you can use `packer plugins install` to manage installation of this plugin.

```sh
$ packer plugins install github.com/pethost-dev/pethost
```

### Components

#### Post-processors

- [pethost](/packer/integrations/pethost-dev/pethost/latest/components/post-processor/pethost) -
  Deploys a pushed Docker image, or a compose.yaml, to a project on Pethost and waits for the
  deploy to end.
