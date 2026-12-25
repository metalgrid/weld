#version 450

layout(location = 0) out vec4 color;

void main() {
    // Use half-pixel integer coordinates so the coverage test has no
    // floating-point boundary or antialiasing ambiguity across drivers.
    ivec2 pixel = ivec2(gl_FragCoord.xy) * 2 + 1;
    const ivec2 center = ivec2(62, 44);
    const ivec2 halfSize = ivec2(40, 24);
    const int radius = 14;
    ivec2 corner = max(abs(pixel - center) - (halfSize - radius), ivec2(0));
    if (corner.x * corner.x + corner.y * corner.y > radius * radius) {
        discard;
    }
    color = vec4(32.0, 184.0, 224.0, 255.0) / 255.0;
}
