"""Read the Windows Installer tables without changing the local installation."""
from pathlib import Path
import msilib
import sys

msi = Path(sys.argv[1]) if len(sys.argv)>1 else Path('dist/Qiping-0.3.0-x64.msi')
assert msi.is_file(), 'installer has not been built'
db = msilib.OpenDatabase(str(msi), msilib.MSIDBOPEN_READONLY)

def rows(sql):
    query = db.OpenView(sql)
    query.Execute(None)
    while (record := query.Fetch()) is not None:
        yield tuple(record.GetString(i+1) for i in range(record.GetFieldCount()))
    query.Close()

properties = dict(rows('SELECT `Property`,`Value` FROM `Property`'))
assert 'ALLUSERS' not in properties
assert properties['ProductVersion']=='0.3.0'
assert dict(rows('SELECT `Directory`,`Directory_Parent` FROM `Directory`'))['INSTALLDIR']=='LocalAppDataFolder'
assert ('ProgramMenuFolder','[#Qiping.exe]') in rows('SELECT `Directory_`,`Target` FROM `Shortcut`')
assert {row[0] for row in rows('SELECT `File` FROM `File`')}=={'Qiping.exe','README.md','THIRD_PARTY.txt'}
assert list(rows('SELECT `Cabinet` FROM `Media`'))==[('#qiping.cab',)]
assert db.GetSummaryInformation(0).GetProperty(msilib.PID_WORDCOUNT)==10
print('Verified per-user MSI, version, shortcuts, CAB and installed files')
