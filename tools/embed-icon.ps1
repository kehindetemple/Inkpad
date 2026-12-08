param(
    [Parameter(Mandatory = $true)][string]$Executable,
    [string]$IconPath = (Join-Path $PSScriptRoot '..\cmd\inkling\Inkling.ico')
)

$ErrorActionPreference = 'Stop'
$Executable = [System.IO.Path]::GetFullPath($Executable)
$IconPath = [System.IO.Path]::GetFullPath($IconPath)

if (-not (Test-Path -LiteralPath $Executable -PathType Leaf)) {
    throw "Executable not found: $Executable"
}
if (-not (Test-Path -LiteralPath $IconPath -PathType Leaf)) {
    throw "Icon not found: $IconPath"
}

if (-not ('Inkling.NativeResource' -as [type])) {
    Add-Type -TypeDefinition @'
using System;
using System.ComponentModel;
using System.IO;
using System.Runtime.InteropServices;

namespace Inkling {
    public static class NativeResource {
        [DllImport("kernel32.dll", EntryPoint="BeginUpdateResourceW", CharSet=CharSet.Unicode, SetLastError=true)]
        private static extern IntPtr BeginUpdateResource(string fileName, [MarshalAs(UnmanagedType.Bool)] bool deleteExistingResources);

        [DllImport("kernel32.dll", EntryPoint="UpdateResourceW", SetLastError=true)]
        [return: MarshalAs(UnmanagedType.Bool)]
        private static extern bool UpdateResource(IntPtr update, IntPtr type, IntPtr name, ushort language, IntPtr data, uint size);

        [DllImport("kernel32.dll", EntryPoint="EndUpdateResourceW", SetLastError=true)]
        [return: MarshalAs(UnmanagedType.Bool)]
        private static extern bool EndUpdateResource(IntPtr update, [MarshalAs(UnmanagedType.Bool)] bool discard);

        [DllImport("kernel32.dll", EntryPoint="LoadLibraryExW", CharSet=CharSet.Unicode, SetLastError=true)]
        private static extern IntPtr LoadLibraryEx(string fileName, IntPtr fileHandle, uint flags);

        [DllImport("kernel32.dll", EntryPoint="FindResourceW", CharSet=CharSet.Unicode, SetLastError=true)]
        private static extern IntPtr FindResource(IntPtr module, IntPtr name, IntPtr type);

        [DllImport("kernel32.dll", EntryPoint="FreeLibrary", SetLastError=true)]
        [return: MarshalAs(UnmanagedType.Bool)]
        private static extern bool FreeLibrary(IntPtr module);

        private static void PutResource(IntPtr update, ushort type, ushort name, byte[] bytes) {
            GCHandle pin = GCHandle.Alloc(bytes, GCHandleType.Pinned);
            try {
                if (!UpdateResource(update, new IntPtr(type), new IntPtr(name), 0, pin.AddrOfPinnedObject(), (uint)bytes.Length))
                    throw new Win32Exception(Marshal.GetLastWin32Error());
            } finally {
                pin.Free();
            }
        }

        public static void SetIcon(string executable, string iconPath) {
            byte[] ico = File.ReadAllBytes(iconPath);
            if (ico.Length < 6 || BitConverter.ToUInt16(ico, 0) != 0 || BitConverter.ToUInt16(ico, 2) != 1)
                throw new InvalidDataException("The supplied file is not a valid ICO image.");
            int count = BitConverter.ToUInt16(ico, 4);
            if (count < 1 || ico.Length < 6 + count * 16)
                throw new InvalidDataException("The ICO directory is incomplete.");

            IntPtr update = BeginUpdateResource(executable, false);
            if (update == IntPtr.Zero)
                throw new Win32Exception(Marshal.GetLastWin32Error());

            bool committed = false;
            try {
                byte[] group = new byte[6 + count * 14];
                BitConverter.GetBytes((ushort)0).CopyTo(group, 0);
                BitConverter.GetBytes((ushort)1).CopyTo(group, 2);
                BitConverter.GetBytes((ushort)count).CopyTo(group, 4);

                for (int i = 0; i < count; i++) {
                    int entry = 6 + i * 16;
                    uint size = BitConverter.ToUInt32(ico, entry + 8);
                    uint offset = BitConverter.ToUInt32(ico, entry + 12);
                    if (size == 0 || offset > ico.Length || (long)offset + size > ico.Length || size > Int32.MaxValue)
                        throw new InvalidDataException("An ICO image entry points outside the file.");

                    byte[] image = new byte[(int)size];
                    Buffer.BlockCopy(ico, (int)offset, image, 0, image.Length);
                    ushort resourceId = (ushort)(0x5001 + i);
                    PutResource(update, 3, resourceId, image);

                    int groupEntry = 6 + i * 14;
                    Buffer.BlockCopy(ico, entry, group, groupEntry, 8);
                    BitConverter.GetBytes(size).CopyTo(group, groupEntry + 8);
                    BitConverter.GetBytes(resourceId).CopyTo(group, groupEntry + 12);
                }

                PutResource(update, 14, 0x5000, group);
                if (!EndUpdateResource(update, false))
                    throw new Win32Exception(Marshal.GetLastWin32Error());
                committed = true;
            } finally {
                if (!committed)
                    EndUpdateResource(update, true);
            }

            IntPtr module = LoadLibraryEx(executable, IntPtr.Zero, 2);
            if (module == IntPtr.Zero)
                throw new Win32Exception(Marshal.GetLastWin32Error());
            try {
                if (FindResource(module, new IntPtr(0x5000), new IntPtr(14)) == IntPtr.Zero ||
                    FindResource(module, new IntPtr(0x5001), new IntPtr(3)) == IntPtr.Zero)
                    throw new InvalidDataException("The executable did not retain its icon group and image resources.");
            } finally {
                FreeLibrary(module);
            }
        }
    }
}
'@
}

[Inkling.NativeResource]::SetIcon($Executable, $IconPath)
Write-Host "Embedded $IconPath in $Executable"
