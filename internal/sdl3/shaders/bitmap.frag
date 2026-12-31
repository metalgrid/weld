#version 450

layout(set = 2, binding = 0) uniform sampler2D bitmap;
layout(std140, set = 3, binding = 0) uniform BitmapUniform {
    vec4 bounds;
    vec4 source;
    vec4 mask;
    vec4 shape;
};

layout(location = 0) out vec4 color;

#include "corner.glsl"

void main() {
    // Use the original destination bounds, not the clipped scissor, so
    // clipping does not stretch or shift the image.
    vec2 fraction = (gl_FragCoord.xy - bounds.xy) / (bounds.zw - bounds.xy);
    vec2 texel = source.xy + fraction * (source.zw - source.xy);
    // Clamp to texel centers within the half-open source region so linear
    // filtering at the edges cannot pick up a neighboring region.
    texel = clamp(texel, source.xy + 0.5, source.zw - 0.5);
    color = texture(bitmap, texel / vec2(textureSize(bitmap, 0)));
    // Samples are premultiplied. Apply coverage to RGB and alpha together.
    if (shape.x > 0.0) color *= cornerCoverage(gl_FragCoord.xy, shape.x, mask);
}
