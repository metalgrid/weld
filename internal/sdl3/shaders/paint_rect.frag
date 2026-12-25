#version 450

layout(std140, set = 3, binding = 0) uniform PaintRect {
    vec4 bounds; // left, top, right, bottom in target pixels
    vec4 rgba;   // straight RGBA; blending applies alpha
    vec4 shape;  // radius, gradient mode (0 solid, 1 vertical, 2 horizontal), padding
    vec4 stop;   // straight RGBA at the far edge of a gradient
} paint;
layout(location = 0) out vec4 outColor;

void main() {
    // The scissor already restricts the draw to the rectangle and its clip.
    // Only the rounded corners need a per-fragment test.
    vec2 p = gl_FragCoord.xy;
    float radius = paint.shape.x;
    if (radius > 0.0) {
        vec2 insetDistance = max(paint.bounds.xy + radius - p, p - (paint.bounds.zw - radius));
        vec2 corner = max(insetDistance, vec2(0.0));
        if (dot(corner, corner) > radius * radius) {
            discard;
        }
    }
    outColor = paint.rgba;
    if (paint.shape.y != 0.0) {
        vec2 span = paint.bounds.zw - paint.bounds.xy;
        vec2 pos = p - paint.bounds.xy;
        float t = paint.shape.y == 1.0 ? pos.y / span.y : pos.x / span.x;
        outColor = mix(paint.rgba, paint.stop, clamp(t, 0.0, 1.0));
    }
}
