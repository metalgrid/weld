# Rebuild the offscreen GPU shaders

Run from the repository root with locally available `glslc` and `spirv-val`:

```sh
cd internal/sdl3/shaders
for shader in rounded.vert rounded.frag paint_rect.frag atlas.vert atlas.frag; do
    glslc --target-env=vulkan1.0 -O "$shader" -o "$shader.spv" || exit 1
    spirv-val --target-env vulkan1.0 "$shader.spv" || exit 1
done
spirv-dis paint_rect.frag.spv | grep -E 'OriginUpperLeft|DescriptorSet|Binding|MemberDecorate|OpTypeStruct|OpTypeVector'
spirv-dis atlas.frag.spv | grep -E 'OriginUpperLeft|DescriptorSet|Binding'
```

The checked-in modules were built with glslc 2026.5 (shaderc) and
validated with SPIRV-Tools 2026.5. Use the same compiler version and flags
for a byte-for-byte comparison. Go embeds the compiled modules; building
or running the GPU proofs requires neither a shader compiler nor a download.

The paint fragment module shares `rounded.vert.spv` with the T04 proof.
Its disassembly should show `OriginUpperLeft`, descriptor set 3, binding 0,
and a uniform struct containing three float `vec4`s at offsets 0, 16, and 32
(48 bytes total). The Go uniform-layout spec checks those same offsets and size.

The T07c atlas vertex input is a 32-byte interleaved record with position,
UV and straight tint at locations 0, 1 and 2 (byte offsets 0, 8 and 16).
The fragment stage samples coverage alpha from one atlas at descriptor set 2,
binding 0, and emits straight RGBA for source-over blending. Neither atlas
shader uses uniforms.
