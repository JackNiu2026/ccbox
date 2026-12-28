using System.Security.Cryptography;

namespace Cage.Windows;

internal static class DeltaCacheTests
{
    public static void Run(string directory)
    {
        var root = Path.Combine(directory, "updates");
        var job = Path.Combine(root, "download-resume");
        Directory.CreateDirectory(job);
        var setup = Path.Combine(job, "Cage-setup.exe");
        var cache = Path.Combine(root, "delta-base.bin");
        var sentinel = Path.Combine(directory, "BoxData");
        File.WriteAllText(sentinel, "unchanged");
        File.WriteAllText(setup, "synthetic first");
        var hash = Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(setup)));
        UpdatePolicy.CacheConfirmedSetup(root, setup, hash);
        if (!File.Exists(cache) || File.Exists(setup) || File.ReadAllText(cache) != "synthetic first")
            throw new Exception("the confirmed base should be moved, not duplicated");
        File.WriteAllText(setup, "synthetic replacement");
        UpdatePolicy.CacheConfirmedSetup(root, setup, hash);
        if (File.ReadAllText(cache) != "synthetic first") throw new Exception("a changed download replaced the cache");
        UpdatePolicy.CacheConfirmedSetup(root, sentinel, Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(sentinel))));
        if (File.ReadAllText(sentinel) != "unchanged") throw new Exception("file outside the download job changed");
        UpdatePolicy.CacheConfirmedSetup(root, setup, Convert.ToHexString(SHA256.HashData(File.ReadAllBytes(setup))));
        if (File.ReadAllText(cache) != "synthetic replacement") throw new Exception("failed to rotate base");
    }
}
