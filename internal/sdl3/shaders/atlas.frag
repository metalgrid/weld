#version 450

layout(set = 2, binding = 0) uniform sampler2D atlas;

layout(location = 0) in vec2 atlasUV;
layout(location = 1) in vec4 glyphTint;
layout(location = 0) out vec4 color;

void main() {
    // Only TTF_IMAGE_ALPHA reaches this pipeline.
    color = vec4(glyphTint.rgb, glyphTint.a * texture(atlas, atlasUV).a);
}
