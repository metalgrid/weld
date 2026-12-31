#version 450

layout(std140, set = 3, binding = 0) uniform PaintRect {
    vec4 bounds; // left, top, right, bottom in target pixels
    vec4 rgba;   // straight RGBA; blending applies alpha
    vec4 shape;  // radius, signed gradient mode, overlying stop alphas
    vec4 stop;   // straight RGBA at the far edge of a gradient
} paint;
layout(location = 0) out vec4 outColor;

#include "corner.glsl"

void main() {
    // The scissor already restricts the draw to the rectangle and its clip.
    // Only the rounded corners need a per-fragment test.
    vec2 p = gl_FragCoord.xy;
    float radius = paint.shape.x;
    float coverage = radius > 0.0 ? cornerCoverage(p, radius, paint.bounds) : 1.0;
    outColor = paint.rgba;
    if (paint.shape.y != 0.0) {
        vec2 span = paint.bounds.zw - paint.bounds.xy;
        vec2 pos = p - paint.bounds.xy;
        float t = abs(paint.shape.y) == 1.0 ? pos.y / span.y : pos.x / span.x;
        t = clamp(t, 0.0, 1.0);
        if (paint.shape.y > 0.0) {
            outColor = mix(paint.rgba, paint.stop, t);
        } else if (coverage < 1.0) {
            // The next gradient leaves (1 - a * coverage) of this base.
            // The shared edge must retain only coverage * (1 - a).
            float a = mix(paint.shape.z, paint.shape.w, t);
            coverage *= (1.0 - a) / (1.0 - a * coverage);
        }
    }
    outColor.a *= coverage;
}
