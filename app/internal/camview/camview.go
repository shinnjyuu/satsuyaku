// Package camview embeds the Android CameraX preview in a MyGo window.
package camview

import (
	"context"
	"encoding/json"

	"github.com/egoist/mygo"
)

const pluginID = "camview"

type Camera struct{ *mygo.PluginView }

func New(w *mygo.Window, initialZoom float64) (*Camera, error) {
	v, err := mygo.NewPluginView(w, pluginID, map[string]any{"zoom": initialZoom})
	if err != nil {
		return nil, err
	}
	return &Camera{v}, nil
}

// OnZoom includes the initial bind, which can happen after SetZoom returns
// while the camera permission dialog is open.
func (c *Camera) OnZoom(fn func(desired, applied float64)) func() {
	return mygo.Native(pluginID).On("zoom", func(data []byte) {
		var event struct {
			ID      int
			Desired float64
			Applied float64
		}
		if json.Unmarshal(data, &event) == nil && event.ID == c.ID {
			fn(event.Desired, event.Applied)
		}
	})
}

func (c *Camera) OnError(fn func(message string)) func() {
	return mygo.Native(pluginID).On("error", func(data []byte) {
		var event struct {
			ID    int
			Error string
		}
		if json.Unmarshal(data, &event) == nil && event.ID == c.ID {
			fn(event.Error)
		}
	})
}

func (c *Camera) Focus(ctx context.Context, x, y float32) (bool, error) {
	var reply struct{ Focused bool }
	err := mygo.Native(pluginID).Call(ctx, "focus", map[string]any{"id": c.ID, "x": x, "y": y}, &reply)
	return reply.Focused, err
}

func (c *Camera) SetZoom(ctx context.Context, ratio float64) (float64, error) {
	var reply struct{ Applied float64 }
	err := mygo.Native(pluginID).Call(ctx, "setZoom", map[string]any{"id": c.ID, "ratio": ratio}, &reply)
	return reply.Applied, err
}

func (c *Camera) TakePhoto(ctx context.Context) (path string, appliedZoom float64, err error) {
	var reply struct {
		Path string
		Zoom float64
	}
	err = mygo.Native(pluginID).Call(ctx, "takePhoto", map[string]any{"id": c.ID}, &reply)
	return reply.Path, reply.Zoom, err
}

func (c *Camera) Destroy() {
	go mygo.Native(pluginID).Call(context.Background(), "dispose", map[string]any{"id": c.ID}, nil)
	c.PluginView.Destroy()
}
