"""Reference-only SQLite write/read probe; not the TEI Writer or authority."""
import sqlite3
import tempfile
from pathlib import Path

BASE = {('W', 'E-1'): ('A', 'B', 10, 1), ('W', 'E-2'): ('A', 'B', 10, 1),
        ('X', 'E-1'): ('A', 'B', 10, 1), ('X', 'E-2'): ('A', 'B', 10, 1)}


def snapshot(path):
    with sqlite3.connect(path) as db:
        return {(s, i): (a, b, w, v) for s, i, a, b, w, v in db.execute('select * from edge')}


def exercise_selected_edit(ref, expected_id):
    # The write target comes from the selected ref, never the oracle.
    assert ref['scope'] == 'W' and ref['subject']['kind'] == 'edge-record'
    assert ref['version'] == 'v1'
    actual_id = ref['subject']['id']
    with tempfile.TemporaryDirectory() as tmp:
        path = Path(tmp) / 'edge.sqlite'
        with sqlite3.connect(path) as db:
            db.execute('create table edge(scope text,id text,src text,dst text,weight integer,version integer,primary key(scope,id))')
            db.executemany('insert into edge values(?,?,?,?,?,?)', [(*key,*value) for key,value in BASE.items()])
        with sqlite3.connect(path) as db:
            assert db.execute('update edge set weight=20,version=2 where scope=? and id=? and version=?',
                              (ref['scope'], actual_id, int(ref['version'][1:]))).rowcount == 1
        observed = snapshot(path)
        expected = dict(BASE)
        expected[('W', expected_id)] = ('A', 'B', 20, 2)
        differences = [(key, expected.get(key), observed.get(key))
                       for key in sorted(expected.keys() | observed.keys())
                       if expected.get(key) != observed.get(key)]
        # Try the old subject version again after the first transaction committed.
        with sqlite3.connect(path) as db:
            assert db.execute('update edge set weight=99,version=3 where scope=? and id=? and version=1',
                              (ref['scope'], actual_id)).rowcount == 0
        assert snapshot(path) == observed
        return differences, observed


if __name__ == '__main__':
    cases = 0
    for target in ('E-1', 'E-2'):
        for actual in ('E-1', 'E-2'):
            ref = {'scope': 'W', 'subject': {'kind': 'edge-record', 'id': actual}, 'version': 'v1'}
            differences, observed = exercise_selected_edit(ref, target)
            assert len(differences) == (0 if actual == target else 2), differences
            cases += 1
    print('PASS SQLite reference probe', cases, 'cases and stale retries')
