#import "ConfigOpts.h"
#import "ConfigExtra.h"
#import "DemoMsg.h"
#import "DemoDetail.h"

int main(void) {
    @autoreleasepool {
        if ([[[ConfigOpts object] valueForKey:@"tars_mode"] integerValue] != 1 ||
            [[[ConfigExtra object] valueForKey:@"tars_count"] integerValue] != 42) return 3;
        DemoMsg *msg = [DemoMsg object];
        [msg setValue:@(-300) forKey:@"tars_id"];
        [msg setValue:@"你好" forKey:@"tars_text"];
        NSData *wire = [msg toData];
        if (![wire writeToFile:@"v2.bin" atomically:YES]) return 1;
        DemoMsg *copy = [DemoMsg fromData:wire];
        if ([[copy valueForKey:@"tars_id"] intValue] != -300 ||
            ![[copy valueForKey:@"tars_text"] isEqual:@"你好"]) return 2;
    }
    return 0;
}
