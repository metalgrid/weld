# Rebuild the offscreen probe shaders

Run from the repository root with locally available `glslc` and `spirv-val`:

```sh
cd internal/sdl3/shaders
for stage in vert frag; do
    glslc --target-env=vulkan1.0 -O "rounded.$stage" -o "rounded.$stage.spv" || exit 1
    spirv-val --target-env vulkan1.0 "rounded.$stage.spv" || exit 1
done
```

The checked-in modules were built with glslc 2026.5 (shaderc) and
validated with SPIRV-Tools 2026.5. Use the same compiler version and flags
for a byte-for-byte comparison. Go embeds the compiled modules; building
or running the probe requires neither a shader compiler nor a download.
