// Build-time only. Give the Go host process its own localized Windows
// display name before Authenticode signing, without changing its filename.
using System;
using System.ComponentModel;
using System.IO;
using System.Runtime.InteropServices;
using System.Text;

public static class CCBoxBackendVersion
{
    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    private static extern IntPtr BeginUpdateResource(string path, bool deleteExisting);
    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    private static extern bool UpdateResource(IntPtr handle, IntPtr type, IntPtr name, ushort lang, byte[] data, uint size);
    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    private static extern bool EndUpdateResource(IntPtr handle, bool discard);

    private static byte[] Build(string version)
    {
        var v = Version.Parse(version.Split('-')[0]);
        uint high = ((uint)checked((ushort)v.Major) << 16) | checked((ushort)v.Minor);
        uint low = (uint)checked((ushort)v.Build) << 16;
        using var stream = new MemoryStream();
        using var w = new BinaryWriter(stream, Encoding.Unicode);
        void Align() { while (stream.Position % 4 != 0) w.Write((byte)0); }
        void Text(string s) => w.Write(Encoding.Unicode.GetBytes(s + "\0"));
        // VERSIONINFO nodes use byte lengths except for UTF-16 string values.
        void Block(string key, int length, bool text, Action contents)
        {
            Align();
            long start = stream.Position;
            w.Write((ushort)0);
            w.Write(checked((ushort)length));
            w.Write((ushort)(text ? 1 : 0));
            Text(key);
            Align();
            contents();
            long end = stream.Position;
            stream.Position = start;
            w.Write(checked((ushort)(end - start)));
            stream.Position = end;
        }
        void Entry(string key, string value) => Block(key, value.Length + 1, true, () => Text(value));
        Block("VS_VERSION_INFO", 52, false, () => {
            foreach (uint field in new uint[] {
                0xFEEF04BD, 0x10000, high, low, high, low, 0x3f, 0, 0x40004, 1, 0, 0, 0
            }) w.Write(field);
            Block("StringFileInfo", 0, true, () => Block("040904B0", 0, true, () => {
                Entry("CompanyName", "CCBox");
                Entry("FileDescription", "CCBox");
                Entry("ProductName", "CCBox");
                Entry("InternalName", "ccbox-core");
                Entry("OriginalFilename", "ccbox-core.exe");
                Entry("ProductVersion", version);
                Entry("FileVersion", version);
            }));
            Block("VarFileInfo", 0, true, () => Block("Translation", 4, false, () => w.Write(0x04B00409u)));
        });
        return stream.ToArray();
    }

    public static void Stamp(string file, string version)
    {
        byte[] data = Build(version);
        var handle = BeginUpdateResource(file, false);
        if (handle == IntPtr.Zero) throw new Win32Exception();
        if (!UpdateResource(handle, (IntPtr)16, (IntPtr)1, 0x409, data, (uint)data.Length))
        {
            var error = new Win32Exception();
            EndUpdateResource(handle, true);
            throw error;
        }
        if (!EndUpdateResource(handle, false)) throw new Win32Exception();
    }
}
