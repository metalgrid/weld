#version 450

layout(std140, set = 3, binding = 0) uniform PaintRect {
    vec4 bounds; // left, top, right, bottom in target pixels
    vec4 rgba;   // straight RGBA; blending applies alpha
    vec4 shape;  // radius, followed by padding
} paint;
layout(location = 0) out vec4 outColor;

void main() {
    // The scissor already restricts the draw to the rectangle and its clip.
    // Only the rounded corners need a per-fragment test.
    float radius = paint.shape.x;
    if (radius > 0.0) {
        vec2 p = gl_FragCoord.xy;
        vec2 insetDistance = max(paint.bounds.xy + radius - p, p - (paint.bounds.zw - radius));
        vec2 corner = max(insetDistance, vec2(0.0));
        if (dot(corner, corner) > radius * radius) {
            discard;
        }
    }
    outColor = paint.rgba;
}
