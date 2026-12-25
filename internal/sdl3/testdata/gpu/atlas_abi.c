/* Compile only. See GPU.md. This file is not part of the Go build. */
#include <stddef.h>
#include <SDL3_ttf/SDL_ttf.h>

#define CHECK_MEMBER(type, member, offset, ctype) \
    _Static_assert(offsetof(type, member) == (offset), #type "." #member " offset"); \
    _Static_assert(_Generic(((type *)0)->member, ctype: 1, default: 0), #type "." #member " type")
#define CHECK_SIGNATURE(fn, type) \
    _Static_assert(_Generic(&(fn), type: 1, default: 0), #fn " signature")

typedef TTF_TextEngine *(SDLCALL *CreateEngine)(SDL_GPUDevice *);
typedef void (SDLCALL *DestroyEngine)(TTF_TextEngine *);
typedef TTF_Text *(SDLCALL *CreateText)(TTF_TextEngine *, TTF_Font *, const char *, size_t);
typedef TTF_GPUAtlasDrawSequence *(SDLCALL *GetDrawData)(TTF_Text *);
typedef void (SDLCALL *DestroyText)(TTF_Text *);
CHECK_SIGNATURE(TTF_CreateGPUTextEngine, CreateEngine);
CHECK_SIGNATURE(TTF_DestroyGPUTextEngine, DestroyEngine);
CHECK_SIGNATURE(TTF_CreateText, CreateText);
CHECK_SIGNATURE(TTF_GetGPUTextDrawData, GetDrawData);
CHECK_SIGNATURE(TTF_DestroyText, DestroyText);

_Static_assert(sizeof(int) == 4 && sizeof(float) == 4 && sizeof(size_t) == 8, "scalar ABI");
_Static_assert(sizeof(TTF_ImageType) == 4, "image type ABI");
_Static_assert(TTF_IMAGE_INVALID == 0 && TTF_IMAGE_ALPHA == 1 && TTF_IMAGE_COLOR == 2 && TTF_IMAGE_SDF == 3, "image type values");
_Static_assert(sizeof(SDL_FPoint) == 8 && _Alignof(SDL_FPoint) == 4, "float point ABI");
CHECK_MEMBER(SDL_FPoint, x, 0, float);
CHECK_MEMBER(SDL_FPoint, y, 4, float);

_Static_assert(sizeof(TTF_GPUAtlasDrawSequence) == 56 && _Alignof(TTF_GPUAtlasDrawSequence) == 8, "atlas sequence ABI");
CHECK_MEMBER(TTF_GPUAtlasDrawSequence, atlas_texture, 0, SDL_GPUTexture *);
CHECK_MEMBER(TTF_GPUAtlasDrawSequence, xy, 8, SDL_FPoint *);
CHECK_MEMBER(TTF_GPUAtlasDrawSequence, uv, 16, SDL_FPoint *);
CHECK_MEMBER(TTF_GPUAtlasDrawSequence, num_vertices, 24, int);
CHECK_MEMBER(TTF_GPUAtlasDrawSequence, indices, 32, int *);
CHECK_MEMBER(TTF_GPUAtlasDrawSequence, num_indices, 40, int);
CHECK_MEMBER(TTF_GPUAtlasDrawSequence, image_type, 44, TTF_ImageType);
CHECK_MEMBER(TTF_GPUAtlasDrawSequence, next, 48, TTF_GPUAtlasDrawSequence *);
