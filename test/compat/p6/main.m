#import "DemoSample.h"

int main(void) {
    @autoreleasepool {
        DemoMsg *message = [DemoMsg new];
        message.id = -300;
        message.text = @"你好";
        if (message.id != -300 || ![message.text isEqualToString:@"你好"] || DemoStateWarm != 1)
            return 1;
        DemoDetail *detail = [DemoDetail new];
        if (detail.status != DemoStateWarm || ![detail.data isKindOfClass:[NSData class]]) return 1;
        puts("Objective-C Foundation passed");
    }
    return 0;
}
