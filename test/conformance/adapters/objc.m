#import "TarsObjectV2.h"

static NSData *unhex(const char *hex) {
    size_t n = strlen(hex);
    NSCAssert(n % 2 == 0, @"odd length");
    NSMutableData *data = [NSMutableData dataWithLength:n/2];
    for (size_t i = 0; i < n; i += 2) {
        unsigned byte;
        NSCAssert(sscanf(hex+i, "%2x", &byte) == 1, @"invalid hex");
        ((unsigned char *)data.mutableBytes)[i/2] = byte;
    }
    return data;
}

static NSString *text(const char *hex) {
    return [[[NSString alloc] initWithData:unhex(hex) encoding:NSUTF8StringEncoding] autorelease];
}

static id scalar(NSString *name, const char *v) {
    if ([name isEqual:@"Binary"]) return unhex(v);
    if ([name hasPrefix:@"Text"]) return text(v);
    if ([name isEqual:@"Boolean"]) return @(!strcmp(v,"true"));
    if ([name isEqual:@"F32"]) {
        uint32_t bits = (uint32_t)strtoul(v,NULL,16);
        float f;
        memcpy(&f,&bits,sizeof(f));
        return @(f);
    }
    if ([name isEqual:@"F64"]) {
        uint64_t bits = strtoull(v,NULL,16);
        double f;
        memcpy(&f,&bits,sizeof(f));
        return @(f);
    }
    return @(strtoll(v,NULL,10));
}

int main(int argc, char **argv) {
    @autoreleasepool {
        NSString *name = [NSString stringWithUTF8String:argv[1]];
        Class type = NSClassFromString([@"Conformance" stringByAppendingString:name]);
        TarsObjectV2 *want = [type object];
        if (!want) return 2;
        NSArray *keys = @[@"tars_data"];
        int start = 3;
        if ([name isEqual:@"OptionalDefaults"]) {
            start = 5;
            keys = @[@"tars_marker",@"tars_priority",@"tars_count",@"tars_label",@"tars_tail"];
            if (strcmp(argv[2],"-")) [want setValue:@(atoi(argv[2])) forKey:keys[1]];
            if (strcmp(argv[3],"-")) [want setValue:@(atoi(argv[3])) forKey:keys[2]];
            if (strcmp(argv[4],"-")) [want setValue:text(argv[4]) forKey:keys[3]];
        } else {
            [want setValue:scalar(name,argv[2]) forKey:keys[0]];
        }
        TarsObjectV2 *got = argc == start ? want : [type object];
        for (int i = start; i < argc; ++i)
            if (![got fromData:unhex(argv[i])]) return 1;
        for (NSString *key in keys) {
            id a = [want valueForKey:key], b = [got valueForKey:key];
            if (![a isEqual:b]) {
                NSLog(@"%@ expected %@ got %@", key, a, b);
                return 1;
            }
        }
        NSData *out = [got toData];
        if (!out) return 1;
        for (NSUInteger i = 0; i < out.length; ++i)
            printf("%02x", ((const unsigned char *)out.bytes)[i]);
    }
    return 0;
}
