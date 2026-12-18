using TestApp;
foreach (var path in args) {
    var bytes = File.ReadAllBytes(path);
    var user = new User();
    user.ReadFrom(new TarsInputStream(bytes));
    var output = new TarsOutputStream();
    user.WriteTo(output);
    if (user.No != int.Parse(Path.GetFileNameWithoutExtension(path)) ||
        user.Name != "Tars" || !bytes.SequenceEqual(output.ToByteArray()))
        throw new Exception(path);
}
Console.WriteLine("PASS C#");
