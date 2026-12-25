/* Compile only. See GPU.md. This file is not part of the Go build. */
#include <stddef.h>
#include <SDL3/SDL_gpu.h>

#define CHECK_SIGNATURE(fn, type) \
    _Static_assert(_Generic(&(fn), type: 1, default: 0), #fn " signature")
#define CHECK_OFFSET(type, member, offset) \
    _Static_assert(offsetof(type, member) == (offset), #type "." #member " offset")

typedef SDL_GPUDevice *(SDLCALL *Create)(SDL_PropertiesID);
typedef bool (SDLCALL *Cancel)(SDL_GPUCommandBuffer *);
typedef void (SDLCALL *Download)(SDL_GPUCopyPass *, const SDL_GPUTextureRegion *,
                                const SDL_GPUTextureTransferInfo *);
typedef SDL_GPUFence *(SDLCALL *Submit)(SDL_GPUCommandBuffer *);
typedef bool (SDLCALL *Wait)(SDL_GPUDevice *, bool, SDL_GPUFence *const *, Uint32);
typedef void (SDLCALL *Release)(SDL_GPUDevice *, SDL_GPUFence *);

CHECK_SIGNATURE(SDL_CreateGPUDeviceWithProperties, Create);
CHECK_SIGNATURE(SDL_CancelGPUCommandBuffer, Cancel);
CHECK_SIGNATURE(SDL_DownloadFromGPUTexture, Download);
CHECK_SIGNATURE(SDL_SubmitGPUCommandBufferAndAcquireFence, Submit);
CHECK_SIGNATURE(SDL_WaitForGPUFences, Wait);
CHECK_SIGNATURE(SDL_ReleaseGPUFence, Release);

_Static_assert(sizeof(void *) == 8 && sizeof(bool) == 1, "64-bit pointer/C bool ABI");
_Static_assert(sizeof(Uint32) == 4 && sizeof(SDL_PropertiesID) == 4, "32-bit scalar ABI");

_Static_assert(sizeof(SDL_GPUTextureRegion) == 40, "texture region size");
CHECK_OFFSET(SDL_GPUTextureRegion, texture, 0);
CHECK_OFFSET(SDL_GPUTextureRegion, mip_level, 8);
CHECK_OFFSET(SDL_GPUTextureRegion, layer, 12);
CHECK_OFFSET(SDL_GPUTextureRegion, x, 16);
CHECK_OFFSET(SDL_GPUTextureRegion, y, 20);
CHECK_OFFSET(SDL_GPUTextureRegion, z, 24);
CHECK_OFFSET(SDL_GPUTextureRegion, w, 28);
CHECK_OFFSET(SDL_GPUTextureRegion, h, 32);
CHECK_OFFSET(SDL_GPUTextureRegion, d, 36);

_Static_assert(sizeof(SDL_GPUTextureTransferInfo) == 24, "texture transfer info size");
CHECK_OFFSET(SDL_GPUTextureTransferInfo, transfer_buffer, 0);
CHECK_OFFSET(SDL_GPUTextureTransferInfo, offset, 8);
CHECK_OFFSET(SDL_GPUTextureTransferInfo, pixels_per_row, 12);
CHECK_OFFSET(SDL_GPUTextureTransferInfo, rows_per_layer, 16);
