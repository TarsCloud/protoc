#include <assert.h>
#ifdef REVERSE
#include "Beta.h"
#include "Alpha.h"
#else
#include "Alpha.h"
#include "Beta.h"
#endif
int main(void) {
    Alpha_Item *a = Alpha_Item_new();
    Beta_Item *b = Beta_Item_new();
    assert(a && b);
    assert(a->state == Alpha_State_Ready && a->state == 7);
    assert(b->state == Beta_State_Ready && b->state == 9);
#ifndef PREFIX
#ifdef REVERSE
    assert(Ready == Beta_State_Ready);
#else
    assert(Ready == Alpha_State_Ready);
#endif
#endif
    Alpha_Item_del(&a);
    Beta_Item_del(&b);
    return 0;
}
