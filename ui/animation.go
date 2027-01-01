package ui

import (
	"cmp"
	"errors"
	"fmt"
	"image"
	"io/fs"
	"time"

	"github.com/metalgrid/weld/internal/animationasset"
	"github.com/metalgrid/weld/internal/imageasset"
)

type animationHandle = animationasset.Handle[Image]

// Animation is an immutable, comparable handle to a sequence of composed image
// frames. Its zero value is invalid. Create animations with LoadAnimationFS.
type Animation struct{ animationHandle }

// Size returns the canvas dimensions in pixels, or zero for an invalid animation.
func (a Animation) Size() image.Point {
	return animationasset.Resolve(a).Size()
}

// AnimationLimits bounds encoded input, the number of frames, and the total
// tightly packed RGBA bytes of all full-canvas frames. Decoder working memory
// is separate. Zero selects the default for each field. Negative limits are invalid.
type AnimationLimits struct {
	MaxEncodedBytes  int64         // Defaults to 16 MiB.
	MaxDecodedBytes  int64         // Defaults to 64 MiB.
	MaxFrames        int           // Defaults to 1024.
	MinFrameDuration time.Duration // Defaults to 10 ms; shorter delays are increased to this value.
}

// LoadAnimationFS loads a GIF, animated WebP or APNG from an application file system.
// It checks the file contents, not the extension, and uses the same file name
// rules as LoadImageFS. It closes the file and does not retain the file system.
// Pass at most one limit set.
func LoadAnimationFS(assets fs.FS, name string, limits ...AnimationLimits) (Animation, error) {
	if len(limits) > 1 {
		return Animation{}, errors.New("ui: expected at most one animation limit set")
	}
	var limit AnimationLimits
	if len(limits) == 1 {
		limit = limits[0]
	}
	if limit.MaxEncodedBytes < 0 || limit.MaxDecodedBytes < 0 || limit.MaxFrames < 0 || limit.MinFrameDuration < 0 {
		return Animation{}, errors.New("ui: animation limits must not be negative")
	}

	data, err := encodedAssetLimit(cmp.Or(limit.MaxEncodedBytes, defaultMaxEncodedImageBytes)).read(assets, name, "animation")
	if err != nil {
		return Animation{}, err
	}
	handle, err := animationasset.Decode(data, animationasset.Limits{
		MaxDecodedBytes:  cmp.Or(limit.MaxDecodedBytes, defaultMaxDecodedImageBytes),
		MaxFrames:        cmp.Or(limit.MaxFrames, 1024),
		MinFrameDuration: cmp.Or(limit.MinFrameDuration, 10*time.Millisecond),
	}, func(view imageasset.View) Image { return Image{imageView: view} })
	if err != nil {
		return Animation{}, fmt.Errorf("ui: load animation %q: %w", name, err)
	}
	return Animation{animationHandle: handle}, nil
}
