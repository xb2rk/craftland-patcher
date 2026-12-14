# R1.7 replication integrity and Project refresh

## Evidence

In the PVZ ui-sync-qa trial on 14 December, the full snapshot fba56db1e623 and incremental a3dd15f32d3f shared the registration fingerprint and generation token. The incremental verdict recorded CustomConfig.fcc, zero closure graphs, stubServe and zero transformed graphs. Both CustomComponent.fccb and the client manifest associated ZombieStateComp with component 100603 and property IDs 100604, 100605 and 100611. The actual client graph changed only six bytes. Its three GetReplicationData operands became 100873, 100874 and 100880. The first call contains the source location Client_ZombieRegistry.fcg line 116, column 81. Server_WeaponCombatV3 also contained the bad ID.

A zero-transform merge should copy that graph intact. The old publication path copied the live compiler output back into cache without checking graph references. The snapshots alone cannot identify the exact writer of the changed bytes. Neither the prefab nor the UI profiler has been shown to cause this drift.

## Changes

- Skip isolated compilation for normalized contract-only changes. Reject registration changes requiring a remap on that path. Preserve quoted string whitespace in the contract fingerprint.
- Use previous-generation indexes for the previous graph. Restrict property substitution to the second replication argument for normal calls. Compare resolved property names in call order across transformed graphs.
- Verify custom component ownership, graph operands and PartialPropItems on the candidate, live merge output, cache stage and served HIT. Reject invalid merges before reporting success. Cache from the candidate directory.
- Require meta.r17.json for both HIT and baseline discovery. Existing meta.json snapshots remain on disk and will be ignored by this wrapper. Expect a first full build.
- Studio ImportAssetsDialog and onFileDrop converge on ImportAssets. ImportSourceFile attaches a child and fires CREATE. Project previously tracked the file type without rebuilding fileNodes in that handler. Refresh via updateFileNodes on the next Vue tick with a fresh list. Preserve search, filters and selection. This does not resolve failed imports or files deliberately excluded by filters.

## Reproduction

Run go test ./... in wrapper. Optional environment variables FC_TEST_FULL and FC_TEST_BAD point to the original compiled directories. FC_TEST_PROJECT and FC_TEST_COMPILER enable a temporary project copy and clean compiler run for TestPVZCleanReplication. The comparison covers custom replication references by graph, API and component property name. It does not prove byte parity or identical gameplay for unrelated edits.

For Studio acceptance, use the trial wrapper in serve mode and the matching ASAR, then build PVZ cold, change only a contract comment, and build again unchanged. Confirm the baseline, contractReuse and HIT records in shadow-log.jsonl. Play through zombie spawn and player exit. Import a sprite with Open, drop another into the active folder, and check both names before manual refresh. Verify filtering and multi-file import.
