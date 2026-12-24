---
title: "Quickstart & Setup"
weight: 2
---

# Quickstart & Setup

## Installation

```bash
go get github.com/BeamFoundry/rays-echo
```

Optionally install the OpenTelemetry sub-module:

```bash
go get github.com/BeamFoundry/rays-echo/pkg/middleware/extras/otel
```

## Application Entrypoint (`main.go`)

Blank-import `github.com/BeamFoundry/rays-echo` and your controller packages so Rays registers embedded default YAML configuration and scans your `EchoController` Beams:

```go
package main

import (
	"os"

	"github.com/BeamFoundry/rays"
	_ "github.com/BeamFoundry/rays-echo"
	_ "myrepo/myapp/pkg/controllers"
)

func main() {
	ctx := rays.ApplicationContext()
	if err := ctx.Initialize(); err != nil {
		err.LogErrorWithStackTrace()
		os.Exit(1)
	}
	ctx.Run()
}
```

## Your First Controller

```go
package controllers

import (
	"net/http"

	"github.com/labstack/echo/v5"

	. "github.com/BeamFoundry/rays-echo/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/core"
	. "github.com/BeamFoundry/rays/pkg/web"
)

type HelloController struct {
	EchoController
	RequestMapping `Path:"/api"`
}

var _, _ = any(&HelloController{}).(Stereotype)

func (this *HelloController) Hello(
	_ struct {
		RequestMapping `Path:"/hello" Method:"GET"`
	},
	c *echo.Context,
) error {
	return c.String(http.StatusOK, "Hello from Rays Echo!")
}
```

Run your application and request `http://localhost:1323/api/hello`.
