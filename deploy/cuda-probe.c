// Enumerate physical CUDA devices through the host driver without allocating
// a CUDA context or linking to a particular toolkit release.
#include <dlfcn.h>
#include <stdio.h>

typedef struct { unsigned char bytes[16]; } UUID;
int main(void) {
    void *lib = dlopen("libcuda.so.1", RTLD_NOW | RTLD_LOCAL);
    if (!lib) return 1;
    int (*init)(unsigned) = dlsym(lib, "cuInit");
    int (*count)(int *) = dlsym(lib, "cuDeviceGetCount");
    int (*get)(int *, int) = dlsym(lib, "cuDeviceGet");
    int (*uuid)(UUID *, int) = dlsym(lib, "cuDeviceGetUuid");
    int n;
    if (!init || !count || !get || !uuid || init(0) || count(&n) || n < 1) return 2;
    for (int i = 0; i < n; i++) {
        int device;
        UUID id;
        if (get(&device, i) || uuid(&id, device)) return 3;
        printf("GPU-");
        for (int j = 0; j < 16; j++) {
            if (j == 4 || j == 6 || j == 8 || j == 10) putchar('-');
            printf("%02x", id.bytes[j]);
        }
        putchar('\n');
    }
    return 0;
}
