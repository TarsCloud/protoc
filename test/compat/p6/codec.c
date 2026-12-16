#include "Codec.h"
#include <assert.h>

static Codec_Packet *sample(int filled) {
    Codec_Packet *p = Codec_Packet_new();
    assert(p && p->item && p->color == Blue);
    assert(strcmp(p->className, "Codec.Packet") == 0);
    p->item->id = -300;
    p->small = 255;
    p->medium = 65535;
    p->large = 4000000000U;
    p->stamp = -10000000000LL;
    if (filled) {
        p->ok = true;
        p->ratio = 2.5;
        p->color = Red;
        assert(!JString_assign(p->label, "sample", 6));
        assert(!JString_assign(p->data, "\0\xff", 2));
        // TUP collection entries contain encoded values, including field tags.
        assert(!JArray_pushBack(p->nums, "\x00\x2a", 2));
        assert(!JMapWrapper_put(p->counts, "\x06\x01x", 3, "\x10\x07", 2));
    }
    return p;
}

int main(int argc, char **argv) {
    assert(argc == 4);
    int filled = atoi(argv[1]);
    Codec_Packet *p = sample(filled);
    TarsOutputStream *out = TarsOutputStream_new();
    assert(!p->writeTo(p, out));
    FILE *f = fopen(argv[2], "wb");
    size_t n = TarsOutputStream_getLength(out);
    assert(f && fwrite(TarsOutputStream_getBuffer(out), 1, n, f) == n);
    fclose(f);
    Codec_Packet_del(&p);
    assert(!p);
    TarsOutputStream_del(&out);

    char bytes[1024];
    f = fopen(argv[3], "rb");
    assert(f);
    n = fread(bytes, 1, sizeof(bytes), f);
    assert(n && n < sizeof(bytes));
    fclose(f);
    p = Codec_Packet_new();
    TarsInputStream *in = TarsInputStream_new();
    assert(!TarsInputStream_setBuffer(in, bytes, n));
    assert(!p->readFrom(p, in));
    assert(p->item->id == -300 && p->stamp == -10000000000LL);
    assert(p->small == 255 && p->medium == 65535 && p->large == 4000000000U);
    assert(p->color == (filled ? Red : Blue));
    assert(p->ok == filled && p->ratio == (filled ? 2.5 : 0.0));
    assert(!strcmp(JString_data(p->label), filled ? "sample" : "hello"));
    assert(JString_size(p->data) == (filled ? 2 : 0));
    if (filled) assert(!memcmp(JString_data(p->data), "\0\xff", 2));
    assert(JArray_size(p->nums) == filled && JMapWrapper_size(p->counts) == filled);
    Codec_Packet_del(&p);
    TarsInputStream_del(&in);
    return 0;
}
