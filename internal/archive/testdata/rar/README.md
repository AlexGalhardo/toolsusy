# RAR fixtures

There is no free RAR writer, so these come from the test suite of
[libarchive](https://github.com/libarchive/libarchive) at tag `v3.8.1`, directory
`libarchive/test`. Each is `test_read_format_<name>.rar.uu`, uudecoded and otherwise unchanged;
`rar4.rar` is `test_read_format_rar.rar.uu`, the old RAR 4 format.

libarchive is distributed under the two-clause BSD licence; its `COPYING` file is kept next to
these as `LICENSE.libarchive`.
