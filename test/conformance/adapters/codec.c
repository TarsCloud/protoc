#include "fields.h"
#include "optional.h"
#include <assert.h>
#include <stdint.h>

static char *unhex(const char *hex) {
    size_t n = strlen(hex);
    assert(n % 2 == 0);
    char *out = malloc(n/2 + 1);
    assert(out);
    for (size_t i = 0; i < n; i += 2) {
        unsigned byte;
        assert(sscanf(hex+i, "%2x", &byte) == 1);
        out[i/2] = (char)byte;
    }
    return out;
}

static void assign(JString *s, const char *v) {
    char *data = unhex(v);
    assert(!JString_assign(s, data, strlen(v)/2));
    free(data);
}

static int equal(JString *a, JString *b) {
    return JString_size(a) == JString_size(b) &&
        (!JString_size(a) || !memcmp(JString_data(a), JString_data(b), JString_size(a)));
}

static Float f32(const char *v) {
    uint32_t bits = strtoul(v, NULL, 16);
    Float f;
    memcpy(&f, &bits, sizeof(f));
    return f;
}
static Double f64(const char *v) {
    uint64_t bits = strtoull(v, NULL, 16);
    Double f;
    memcpy(&f, &bits, sizeof(f));
    return f;
}

// Use each generated type's own methods. Repeated inputs share one destination.
#define CHECK(T, start, init, match) if (!strcmp(argv[1], #T)) { \
    Conformance_##T *want = Conformance_##T##_new(), *got = Conformance_##T##_new(); \
    assert(want && got); \
    init; \
    for (int i = start; i < argc; ++i) { \
        char *raw = unhex(argv[i]); \
        TarsInputStream *in = TarsInputStream_new(); \
        assert(in && !TarsInputStream_setBuffer(in, raw, strlen(argv[i])/2)); \
        assert(!got->readFrom(got, in)); \
        TarsInputStream_del(&in); \
        free(raw); \
    } \
    if (argc > start && !(match)) { fprintf(stderr, #T " decoded fields differ\n"); return 1; } \
    TarsOutputStream *out = TarsOutputStream_new(); \
    assert(out && !want->writeTo(argc == start ? want : got, out)); \
    for (size_t j = 0; j < TarsOutputStream_getLength(out); j++) \
        printf("%02x", (unsigned char)TarsOutputStream_getBuffer(out)[j]); \
    TarsOutputStream_del(&out); \
    Conformance_##T##_del(&want); \
    Conformance_##T##_del(&got); \
    return 0; \
}

#define SCALAR(T, expr) CHECK(T, 3, want->data = (expr), !memcmp(&want->data, &got->data, sizeof(got->data)))
#define STRING(T) CHECK(T, 3, assign(want->data, v), equal(want->data, got->data))

int main(int argc, char **argv) {
    assert(argc >= 3);
    const char *v = argv[2];
    SCALAR(I32, atoi(v))
    SCALAR(Tag14, atoi(v))
    SCALAR(Tag15, atoi(v))
    SCALAR(Tag255, atoi(v))
    SCALAR(U8, atoi(v))
    SCALAR(U16, atoi(v))
    SCALAR(U32, strtoul(v,NULL,10))
    SCALAR(I64, strtoll(v,NULL,10))
    SCALAR(Boolean, !strcmp(v,"true"))
    SCALAR(F32, f32(v))
    SCALAR(F64, f64(v))
    STRING(Text)
    STRING(Text1)
    STRING(Binary)
    CHECK(OptionalDefaults, 5, {
        assert(argc >= 5);
        if (strcmp(v,"-")) want->priority = atoi(v);
        if (strcmp(argv[3],"-")) want->count = atoi(argv[3]);
        if (strcmp(argv[4],"-")) assign(want->label, argv[4]);
    }, got->marker == 0 && got->tail == 0 && got->priority == want->priority &&
       got->count == want->count && equal(got->label,want->label))
    return 2;
}
