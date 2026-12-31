# Rebuild the offscreen GPU shaders

Run from the repository root with locally available `glslc` and `spirv-val`:

```sh
cd internal/sdl3/shaders
for shader in rounded.vert rounded.frag paint_rect.frag bitmap.frag path.frag atlas.vert atlas.frag; do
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
and a uniform struct containing four float `vec4`s at offsets 0, 16, 32, and
48 (64 bytes total). The Go uniform-layout spec checks those offsets and size.
The shader applies the same rounded mask for solid fills, gradient fills, and
individual shadow layers. It interpolates straight RGBA before source-over
blending, and uses the original rectangle rather than the clipped scissor for
the gradient ramp.

The shape vector stores the physical radius and gradient mode. Zero selects
a solid color. Modes 1 and 2 select vertical and horizontal gradients.
A negative mode marks a solid base under a matching gradient. The last two
components then hold the gradient stop alphas. The shader counts covered
columns per sample row only at curved boundary pixels. It multiplies straight
alpha by coverage, not RGB.

The path fragment shader uses the fullscreen triangle. Set 2, binding 0 holds a read-only array of vec4 records.
Set 3, binding 0 holds premultiplied color, the block index, the scissor Y origin and the fill rule.
Each eight-row band header gives the relative first edge, edge count and half-open horizontal extent.
A directed edge stores both physical endpoints. The shader counts covered samples on an 8×8 lattice.

The bitmap fragment shader uses the same fullscreen triangle. It binds a sampled
RGBA texture at set 2, binding 0. Its four `vec4` values at set 3, binding 0
hold the original destination, half-open source bounds, border interior and shape.
A positive shape.x selects the inner radius. Both rectangle and bitmap shaders
use `corner.glsl`. Rebuild both after changes. Bitmap samples already include
alpha, so coverage scales all four channels. The source color factor is one.

The T07c atlas vertex input is a 32-byte interleaved record with position,
UV and straight tint at locations 0, 1 and 2 (byte offsets 0, 8 and 16).
The fragment stage samples coverage alpha from one atlas at descriptor set 2,
binding 0, and emits straight RGBA for source-over blending. Neither atlas
shader uses uniforms.
