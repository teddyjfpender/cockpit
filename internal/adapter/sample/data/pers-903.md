{"repo":"perseverance","number":903,"title":"Bind the application journal to the staged input","author":"skyland","state":"open","base":"main","head":"swarm/skyland/bind-journal-staged","review":"changes","ci":"failed","labels":["storage:00782a","safety:e32017"],"hours":21}
A crash between *stage* and *journal* could leave a journal entry that names a decision but not the bytes that were staged for it. Recovery then trusts whatever it finds.

Now the journal entry holds the digest of the staged input, and recovery compares them before it writes anything.

- A mismatch **fails closed**. It does not repair, roll back or guess.
- The schema version goes from 14 to 15. Version 14 entries are refused, not migrated: a node has at most one pending entry.

Needs a decision: is refusing to open right for a validator that was stopped in the middle of an upgrade?
