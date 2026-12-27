const assert = require("assert").strict;
for (const mode of ["js", "ts"]) {
    for (const version of ["old", "new"]) {
        const { Demo } = require("./" + mode + "-" + version + "/FlagsTars");
        const flags = new Demo.Flags();
        assert.equal(flags.enabled, version === "old");
        assert.equal(flags.active, version === "old");
        assert.equal(flags.yes, true);
        assert.equal(flags.no, false);
    }
}
