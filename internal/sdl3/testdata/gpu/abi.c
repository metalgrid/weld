/* Compile only. See GPU.md. This file is not part of the Go build. */
#include <stddef.h>
#include <SDL3/SDL_gpu.h>

#define CHECK_SIGNATURE(fn, type) \
    _Static_assert(_Generic(&(fn), type: 1, default: 0), #fn " signature")
#define CHECK_OFFSET(type, member, offset) \
    _Static_assert(offsetof(type, member) == (offset), #type "." #member " offset")
#define CHECK_MEMBER(type, member, offset, size) \
    CHECK_OFFSET(type, member, offset); \
    _Static_assert(sizeof(((type *)0)->member) == (size), #type "." #member " size")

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

typedef void (SDLCALL *Blit)(SDL_GPUCommandBuffer *, const SDL_GPUBlitInfo *);
CHECK_SIGNATURE(SDL_BlitGPUTexture, Blit);

typedef bool (SDLCALL *Idle)(SDL_GPUDevice *);
typedef bool (SDLCALL *ClaimWindow)(SDL_GPUDevice *, SDL_Window *);
typedef void (SDLCALL *ReleaseWindow)(SDL_GPUDevice *, SDL_Window *);
typedef SDL_GPUTextureFormat (SDLCALL *SwapchainFormat)(SDL_GPUDevice *, SDL_Window *);
typedef bool (SDLCALL *AcquireSwapchain)(SDL_GPUCommandBuffer *, SDL_Window *, SDL_GPUTexture **,
                                        Uint32 *, Uint32 *);
CHECK_SIGNATURE(SDL_WaitForGPUIdle, Idle);
CHECK_SIGNATURE(SDL_ClaimWindowForGPUDevice, ClaimWindow);
CHECK_SIGNATURE(SDL_ReleaseWindowFromGPUDevice, ReleaseWindow);
CHECK_SIGNATURE(SDL_GetGPUSwapchainTextureFormat, SwapchainFormat);
CHECK_SIGNATURE(SDL_WaitAndAcquireGPUSwapchainTexture, AcquireSwapchain);

_Static_assert(sizeof(SDL_GPUBlitRegion) == 32, "blit region size");
_Static_assert(_Alignof(SDL_GPUBlitRegion) == 8, "blit region alignment");
CHECK_MEMBER(SDL_GPUBlitRegion, texture, 0, 8);
CHECK_MEMBER(SDL_GPUBlitRegion, mip_level, 8, 4);
CHECK_MEMBER(SDL_GPUBlitRegion, layer_or_depth_plane, 12, 4);
CHECK_MEMBER(SDL_GPUBlitRegion, x, 16, 4);
CHECK_MEMBER(SDL_GPUBlitRegion, y, 20, 4);
CHECK_MEMBER(SDL_GPUBlitRegion, w, 24, 4);
CHECK_MEMBER(SDL_GPUBlitRegion, h, 28, 4);

_Static_assert(sizeof(SDL_GPUBlitInfo) == 96, "blit info size");
_Static_assert(_Alignof(SDL_GPUBlitInfo) == 8, "blit info alignment");
CHECK_MEMBER(SDL_GPUBlitInfo, source, 0, 32);
CHECK_MEMBER(SDL_GPUBlitInfo, destination, 32, 32);
CHECK_MEMBER(SDL_GPUBlitInfo, load_op, 64, 4);
CHECK_MEMBER(SDL_GPUBlitInfo, clear_color, 68, 16);
CHECK_MEMBER(SDL_GPUBlitInfo, flip_mode, 84, 4);
CHECK_MEMBER(SDL_GPUBlitInfo, filter, 88, 4);
CHECK_MEMBER(SDL_GPUBlitInfo, cycle, 92, 1);
CHECK_MEMBER(SDL_GPUBlitInfo, padding1, 93, 1);
CHECK_MEMBER(SDL_GPUBlitInfo, padding2, 94, 1);
CHECK_MEMBER(SDL_GPUBlitInfo, padding3, 95, 1);

_Static_assert(sizeof(SDL_FColor) == 16, "float color size");
_Static_assert(_Alignof(SDL_FColor) == 4, "float color alignment");
CHECK_MEMBER(SDL_FColor, r, 0, 4);
CHECK_MEMBER(SDL_FColor, g, 4, 4);
CHECK_MEMBER(SDL_FColor, b, 8, 4);
CHECK_MEMBER(SDL_FColor, a, 12, 4);
