package graphics

import "github.com/mokiat/lacking/render"

func releaseResource[T render.Resource](resource T) {
	if any(resource) != nil {
		resource.Release()
	}
}
