#include "Hello.h"
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

int main(int argc, char **argv) {
    if (argc < 2) return 1;
    for (int arg = 1; arg < argc; ++arg) {
        char data[32];
        FILE *file = fopen(argv[arg], "rb");
        if (!file) return 2;
        size_t size = fread(data, 1, sizeof(data), file);
        fclose(file);
        TestApp_User *user = TestApp_User_new();
        TarsInputStream *in = TarsInputStream_new();
        TarsOutputStream *out = TarsOutputStream_new();
        int error = !user || !in || !out ||
            TarsInputStream_setBuffer(in, data, size) || user->readFrom(user, in) ||
            user->no != strtol(argv[arg], NULL, 10) || strcmp(JString_data(user->name), "Tars") ||
            user->writeTo(user, out) || size != TarsOutputStream_getLength(out) ||
            memcmp(data, TarsOutputStream_getBuffer(out), size);
        if (user) TestApp_User_del(&user);
        if (in) TarsInputStream_del(&in);
        if (out) TarsOutputStream_del(&out);
        if (error) {
            fprintf(stderr, "C round trip failed for %s\n", argv[arg]);
            return 3;
        }
    }
    puts("PASS C");
    return 0;
}
