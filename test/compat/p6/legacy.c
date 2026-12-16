#include "Sample.h"
#include <assert.h>

int main(void) {
    Demo_Msg *msg = Demo_Msg_new();
    TarsOutputStream *os = TarsOutputStream_new();
    assert(msg && os);
    msg->id = -300;
    JString_assign(msg->text, "你好", strlen("你好"));
    assert(msg->writeTo(msg, os) == TARS_SUCCESS);
    size_t len = TarsOutputStream_getLength(os);
    // Tars_c.c logs JString lengths to stdout, keep wire bytes separate.
    FILE *file = fopen("c.bin", "wb");
    assert(file);
    assert(fwrite(TarsOutputStream_getBuffer(os), 1, len, file) == len);
    assert(fclose(file) == 0);
    Demo_Msg_del(&msg);
    TarsOutputStream_del(&os);
    return 0;
}
