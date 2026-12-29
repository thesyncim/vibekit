# API Reference

Exported surface across all 25 packages in `github.com/thesyncim/vibekit` (verified with `go doc -all`).

## `bitmap`

Import: `github.com/thesyncim/vibekit/bitmap`

- **Constants**: `ChunkBits = 16`, `ChunkSize = 65536`, `ChunkWords = 1024`, `MaxArrayCard = 4096`.
- **Errors**: `ErrCorrupt`.
- **Types**:
  - `ChunkKind` (`ChunkArray`, `ChunkBitmap`, `ChunkRun`)
  - `ChunkMeta` (`Key`, `Kind`, `Card`, `ArrOff`, `ArrLen`, `BmpOff`, `RunOff`, `RunLen`)
  - `Span` (`Off`, `Len`, `Card`)
  - `Scratch` (`ChunkBuf`, `HitBuf`, `RunBuf`, `IDsBuf`)
  - `Arena` (`Chunks`, `Arrays`, `Bitmaps`, `Runs`) — `AppendSorted`, `LoadSpanBitmap`, `OrSpanBitmap`, `AndSpanBitmap`
  - `Bitmap` (`Card`, `Chunks`, `Arrays`, `Bitmaps`, `Runs`) — `Build`, `Unmarshal`, `Contains`, `ChunkContains`, `FindChunk`, `LoadChunkInto`, `AndChunkInto`, `AndNotChunkInto`, `EstimatedBytes`, `MarshalAppend`, `SetSorted`
- **Functions**: `AndInto`, `ClearRunBits`, `MaterializeIDsInto`, `OrderSpansByCard`, `SetRunBits`, `UnmarshalInto`.

## `bufpoison`

Import: `github.com/thesyncim/vibekit/bufpoison`

- **Constants**: `Enabled` (`true` under `-race` or `-tags bufpoison`, `false` otherwise), `Pattern = 0xDB`.
- **Functions**: `Fill(b []byte)`.

## `bytemap`

Import: `github.com/thesyncim/vibekit/bytemap`

- **Errors**: `ErrArenaOverflow`.
- **Interfaces**:
  - `ArenaRegion` (`Bytes() ([]byte, error)`, `Close() error`)
  - `ArenaBackend` (`Alloc(size int) (ArenaRegion, error)`)
- **Types**:
  - `Table[V any]` — `NewTable`, `NewTableWithBackend`, `ArenaBytes`, `Close`, `Delete`, `DeleteString`, `Get`, `GetOrPut`, `GetPtr`, `GetPtrString`, `GetString`, `Has`, `HasString`, `Iterate`, `KeyAt`, `Len`, `Put`, `PutString`, `Reserve`, `Reset`, `SlotCount`
  - `BytesTable` — `NewBytesTable`, `NewBytesTableWithBackend`, `Close`, `Delete`, `DeleteString`, `Get`, `GetString`, `Has`, `HasString`, `Iterate`, `KeyArenaBytes`, `Len`, `Put`, `PutString`, `Reserve`, `Reset`, `SlotCount`, `ValArenaBytes`
  - `Set` — `NewSet`, `NewSetWithBackend`, `Add`, `AddString`, `Close`, `Delete`, `DeleteString`, `Has`, `HasString`, `Iterate`, `KeyAt`, `Len`, `PutString`, `Reserve`, `Reset`
  - `OrderedSlab` — `NewOrderedSlab`, `NewOrderedSlabWithBackend`, `Append`, `Bytes`, `Close`, `Get`, `Len`, `Reset`, `Truncate`

## `coremesh`

Import: `github.com/thesyncim/vibekit/coremesh`

- **Types**:
  - `SPSC[T any]` — `NewSPSC`, `Cap`, `Drain`, `Empty`, `Len`, `PushBatch`, `TryPop`, `TryPush`
  - `MPSC[T any]` — `NewMPSC`, `Cap`, `Drain`, `Empty`, `Len`, `PushSpin`, `TryPop`, `TryPush`
  - `Mesh[T any]` — `NewMesh`, `Cores`, `Drain`, `Pending`, `PendingPtr`, `Send`, `SetSleeping`, `SetWake`

## `cores`

Import: `github.com/thesyncim/vibekit/cores`

- **Functions**: `Count() int`, `Reserve(loops int) (release func())`.

## `cpufeatures`

Import: `github.com/thesyncim/vibekit/cpufeatures`

- **Types**: `Features` (`Arch`, `Source`, `HasSSE42`, `HasAVX`, `HasAVX2`, `HasAVX512`, `HasAVX512BW`, `HasAVX512DQ`, `HasAVX512VL`, `HasBMI2`, `HasFMA`, `HasASIMD`, `HasCRC32`, `HasAES`, `HasPMULL`, `HasSVE`; method `String() string`).
- **Functions**: `Host() Features`, `HasAVX() bool`, `HasAVX2() bool`, `HasAVX512() bool`, `HasASIMD() bool`, `HasCRC32() bool`, `OverrideForTest(f *Features) func()`.

## `cpuwait`

Import: `github.com/thesyncim/vibekit/cpuwait`

- **Types**:
  - `Backoff` — `Reset`, `Spin`
- **Functions**: `Pause()`.

## `crc32c`

Import: `github.com/thesyncim/vibekit/crc32c`

- **Variables**: `Table = crc32.MakeTable(crc32.Castagnoli)`.
- **Functions**: `Checksum(b []byte) uint32`, `Update(crc uint32, b []byte) uint32`.

## `delta`

Import: `github.com/thesyncim/vibekit/delta`

- **Constants**: `MagicMVB1 = 0x3142564d`, `MVBLeafRows = 4096`.
- **Errors**: `ErrMVBOutOfRange`, `ErrMVBNonMonotonicTS`, `ErrCorruptMVB1`.
- **Types**:
  - `MVCCBitsetStats` (`NumRows`, `NumLeaves`, `DirtyLeaves`, `LiveDeltas`, `AllVisibleBits`, `HeaderBytes`, `DirtyBytes`, `TotalMVCCBytes`, `ReclaimedSlots`, `RestoredLeaves`)
  - `MVCCBitset` — `NewMVCCBitset`, `OpenMVCCBitset`, `AdvanceHorizon`, `Delete`, `MarshalInto`, `NumLeaves`, `NumRows`, `Read`, `ScanSum`, `Stats`, `Update`

## `fastconv`

Import: `github.com/thesyncim/vibekit/fastconv`

- **Variables**: `DigitPairs [200]byte`.
- **Functions**: `AppendInt64`, `AppendUint64`, `FastDaysFromCivil`, `ParseFloat64Fast`, `ParseUint64Fast`, `SWARIs4Digits`, `SWARIs8Digits`, `SWARMatchByte`, `SWARParse4DigitsLE`, `SWARParse8DigitsLE`.

## `filterset`

Import: `github.com/thesyncim/vibekit/filterset`

- **Functions**: `AndInto`, `AndNotInto`, `AndNotWordsInto`, `OrInto`, `WordLen`.
- **Types**:
  - `FilterSet` — `FromWords`, `New`, `NewFull`, `AnyInRange`, `AnyInWordRange`, `AppendLiveOrdinals`, `AppendOrdinals`, `Clear`, `ClearAll`, `ClearRange`, `Clone`, `CopyInto`, `Equal`, `Has`, `HasUint64`, `IsEmpty`, `MaxOrd`, `NextSet`, `Popcount`, `Recount`, `Reset`, `Set`, `SetAll`, `SetRange`, `Word`, `WordCount`, `Words`

## `flatmap`

Import: `github.com/thesyncim/vibekit/flatmap`

- **Constraints**: `IntKey` (`~uint32 | ~uint64 | ~int32 | ~int64 | ~uint | ~int`).
- **Types**:
  - `Table[K IntKey, V any]` — `NewTable`, `Cap`, `Clear`, `Clone`, `Delete`, `DeleteGet`, `Get`, `GetPtr`, `Has`, `Len`, `Put`, `PutIfAbsent`, `Range`, `Reserve`, `Reset`, `Set`, `SlotAt`
  - `Set[K IntKey]` — `NewSet`, `Add`, `AppendTo`, `Clear`, `Delete`, `Has`, `Len`, `Range`, `Reserve`, `Reset`
  - `SmallSet[K IntKey]` — `Add`, `AppendTo`, `Delete`, `Has`, `Len`, `Reset`

## `netpoll`

Import: `github.com/thesyncim/vibekit/netpoll`

- **Functions**: `WrapAdaptivePollConn(conn net.Conn) net.Conn` (adaptive non-blocking polling on `unix`; identity wrapper on `!unix`).

## `nodemem`

Import: `github.com/thesyncim/vibekit/nodemem`

- **Constants**: `Quantum = int64(32 << 10)`, `SQLStateOutOfMemory = "53200"`.
- **Errors**: `ErrConnectionMemory`, `ErrQueryMemory`, `ErrQueryShed`, `ErrRaftMemory`, `QueryShareError`.
- **Types**:
  - `Plan` — `PlanFor`, `Bytes`, `ClearBytes`, `Describe`, `Finite`, `GoHeapBytes`, `ReleaseBytes`, `SoftClearBytes`, `SoftTripBytes`, `TripBytes`
  - `Ledger` — `NewLedger`, `Installed`, `Observe`, `Plan`, `PressureLevel`, `SetLogf`, `SetPressureCallback`, `SetSampler`, `Share`, `Stats`
  - `Reservation` — `Active`, `Begin`, `Bytes`, `Epoch`, `Raise`, `RaiseOwned`, `Release`, `Shed`, `ShedSignal`
  - `Share` — `Add`, `Limit`, `OverShare`, `Reclaim`, `ReclaimRuns`, `ReclaimedBytes`, `Refused`, `Release`, `ReserveAtLeast`, `SetReclaimer`, `TryReserve`, `TryReserveOrReclaim`, `Used`
  - `OffHeapStats` (`Epoch`, `TotalLiveBytes`, `TotalLiveAllocs`, `TotalPeakBytes`, `TotalAllocs`, `TotalFrees`, `TotalDoubleFrees`, `TotalUseAfterClose`)
  - `PressureCallback`, `PressureLevel` (`PressureNormal`, `PressureSoft`, `PressureCritical`), `ShareID` (`SharePageCache`, `ShareQuery`, `ShareConnection`, `ShareRaft`, `Shares`), `ShareMode`, `ShareSpec`, `Stats`
- **Functions**: `BoundCovering`, `Install`, `SetOffHeapStats`.

## `orderedkey`

Import: `github.com/thesyncim/vibekit/orderedkey`

- **Errors**: `ErrMalformedKey`, `ErrKeyTruncated`.
- **Types**:
  - `Direction` (`Ascending`, `Descending`)
  - `Kind` (`KindNull`, `KindBool`, `KindNumber`, `KindString`)
  - `Component` (`Kind`, `Bool`, `Descending`, `PayloadStart`, `PayloadEnd`)
- **Functions**: `AppendBool`, `AppendInt64Ascending`, `AppendJSONString`, `AppendNull`, `AppendNumber`, `AppendNumberString`, `AppendString`, `AppendStringString`, `AscendingNumberEnd`, `DecodeComponent`, `JSONStringEncodedSize`, `NumberEncodedSize`, `SmallInteger`, `StringEncodedSize`.

## `pageio`

Import: `github.com/thesyncim/vibekit/pageio`

- **Types**:
  - `WALSyncMethod` (`WALSyncAuto`, `WALSyncFsync`, `WALSyncFdatasync`, `WALSyncFsyncWritethrough`) — `String`
  - `WriteBuffer` — `NewWriteBuffer`, `Advance`, `Append`, `Bytes`, `Cap`, `FlushAt`, `FlushAtAndDataSync`, `FlushAtAndFullSync`, `Len`, `Reserve`, `Reset`
- **Functions**: `DataBarrier`, `DataSync`, `DefaultWALSyncMethod`, `EffectiveWALSyncMethod`, `FilesystemSync`, `FullSync`, `FullSyncFD` (`darwin`/`linux`), `ParseWALSyncMethod`, `PreallocateExact`, `PreallocateFile`, `PreallocateFileFromSize`, `SetDefaultWALSyncMethod`, `SyncDataFD` (`darwin`/`linux`), `WriteFullAt`.

## `processprofile`

Import: `github.com/thesyncim/vibekit/processprofile`

- **Functions**: `StartFromEnv(label string) (stop func(), err error)` (reads `VIBEDB_PROFILE_DIRECTORY` and `VIBEDB_PROFILE_DURATION`, default `60s`, range `1s..5m`).

## `ratelimit`

Import: `github.com/thesyncim/vibekit/ratelimit`

- **Constants**: `Burst = time.Second`.
- **Types**:
  - `Backoff` — `Wait`
  - `Bandwidth` — `NewBandwidth`, `Burst`, `Limit`, `ReadSize`, `WaitBytes`, `WaitN`
  - `Limiter` — `Charge`, `Ready`, `Take`
  - `RetryPolicy` (`MaxAttempts`, `InitialDelay`, `MaxDelay`, `Jitter`, `IsRetryable`) — `DefaultRetryPolicy`, `Backoff`
- **Functions**: `Now() int64`, `TransientIO(err error) bool`.

## `resourceguard`

Import: `github.com/thesyncim/vibekit/resourceguard`

- **Constants**: `DefaultNodeDiskSoftPressurePct = 85`, `FDReserve = 1024`, `MaxMemoryFlagUsage`, `SQLStateDiskFull = "53100"`.
- **Errors**: `ErrDiskProbeUnsupported`, `ErrDiskSoftPressure`, `ErrDiskWatermarkExceeded`, `ErrFDBudgetExceeded`, `ErrMemoryWatermarkExceeded`, `ErrResourceWatermarkExceeded`.
- **Types**:
  - `Guard` — `New`, `StartNode`, `InstalledGuard`, `AdmitRead`, `AdmitSchemaChange`, `AdmitWrite`, `AdmitWriteClass`, `DiskGuard`, `MaybeRefresh`, `NodeLedger`, `Refresh`, `Snapshot`
  - `DiskSpaceGuard` — `NewDiskSpaceGuard`, `Admit`, `AdmitBulkWrite`, `AdmitCriticalWrite`, `AdmitUserWrite`, `DirSnapshots`, `HardClearBytes`, `MaybeRefresh`, `Refresh`, `Snapshot`, `SoftClearBytes`, `Tier`
  - `DiskDirSnapshot`, `DiskPressureEvent`, `DiskSpaceOptions` (`NodeDiskSpaceOptions`), `DiskSpaceSnapshot`, `DiskStat`, `DiskTier` (`DiskTierNormal`, ...)
  - `FDDemand`, `MemoryPlan` (`ConfigureProcessMemory`, `Describe`), `MemorySource` (`MemorySourceNone`, `MemorySourceResidentAnon`, `MemorySourceRuntimeMapped`, `MemorySourceInjected`), `Options`, `Snapshot`, `SpaceIntent`, `WriteClass`
- **Functions**: `CgroupMemoryLimit`, `CheckDiskWatermark`, `CheckFDBudget`, `DerivedMaxMemoryBytes`, `FDSoftLimit`, `GoMemoryLimitFor`, `InstallGuard`, `NodeBoundBytes`, `OffHeapMappedBytes`, `OpenFDCount`, `RefreshCgroupMemoryLimit`, `SetOffHeapMappedBytes`.

## `rowlock`

Import: `github.com/thesyncim/vibekit/rowlock`

- **Constants**: `DefaultLeaseTTL = 30 * time.Second`.
- **Types**:
  - `Strength` (`None`, `KeyShare`, `Share`, `NoKeyUpdate`, `Update`) — `ConflictsWith`, `IsExclusive`, `Valid`
  - `WaitMode` (`Block`, `NoWait`, `SkipLocked`) — `Valid`
- **Functions**: `Acquired`, `BitmapBytes`, `LeaseTTL`, `SetAcquired`.

## `runtimeopt`

Import: `github.com/thesyncim/vibekit/runtimeopt`

- **Constants**: `DefaultOffHeapGOGC = 400`.
- **Types**:
  - `Config` (`OffHeapHeavy`, `MemoryLimitBytes`, `OffHeapGOGC`)
  - `Report` (`AppliedMemoryLimit`, `MemoryLimitSource`, `AppliedGOGC`, `GOGCSource`, `AsyncPreemptOff`)
- **Functions**: `PinCore(core int) (unlock func(), pinned bool, err error)` (affinity pinning on `linux`; thread lock only elsewhere), `Tune(cfg Config) Report`.

## `saslprep`

Import: `github.com/thesyncim/vibekit/saslprep`

- **Errors**: `ErrInvalidUTF8`, `ErrProhibited`, `ErrInvalidBidi`.
- **Functions**: `Normalize(s string) (string, error)` (RFC 4013 SASLprep / RFC 3454 with zero-allocation printable ASCII fast path, Table B.1 deletion, Table C.1.2 space mapping, pure-Go NFKC subset covering Hangul/Latin-1/Latin Extended-A/fullwidth ASCII/common compatibility sequences, Tables C.1.2–C.9 prohibition checks, and RFC 3454 §6 bidi validation).

## `sequence`

Import: `github.com/thesyncim/vibekit/sequence`

- **Errors**: `ErrBusy`, `ErrExhausted`, `ErrInvalid`, `ErrNotDefined`, `ErrNotFound`, `ErrOutOfRange`.
- **Types**:
  - `Options` (`HasDataType`, `DataType`, `HasIncrement`, `Increment`, `HasMinValue`, `NoMinValue`, `MinValue`, `HasMaxValue`, `NoMaxValue`, `MaxValue`, `HasStart`, `Start`, `HasRestart`, `HasRestartValue`, `RestartValue`, `HasCache`, `Cache`, `HasCycle`, `Cycle`, `HasOwnedBy`, `OwnedByNone`, `OwnedByTable`, `OwnedByColumn`)
  - `State` — `Create`, `Alter`, `Merge`, `Validate`
  - `Sequence` — `New`, `Change`, `Drop`, `ID`, `Is`, `Lock`, `Name`, `Next`, `Observe`, `Position`, `Reset`, `Set`, `Unlock`
  - `Session` — `CurrVal`, `ExpectRows`, `Forget`, `LastVal`, `NextVal`, `SetVal`, `Settle`
  - `Source`, `Store`
- **Functions**: `NewID() uint64`, `TypeBounds(dataType string) (low, high int64)`.

## `settings`

Import: `github.com/thesyncim/vibekit/settings`

- **Constants**: `MaxTransactionWriteBytes`, `SQLStateConfigurationLimitExceeded = "53400"`, `SQLStateInvalidParameterValue = "22023"`.
- **Types**:
  - `Setting` — `All`, `Lookup`, `BaseText`, `Bytes`, `Exceeded`, `FormatInt`, `Limit`, `Millis`, `MustDefault`, `Parse`, `Report`
  - `Catalog` — `Clone`, `DropDatabase`, `DropRole`, `Empty`, `IsZero`, `Normalize`, `RenameRole`, `Reset`, `Resolve`, `Set`, `Validate`
  - `Applied`, `Context` (`ContextInternal`, ...), `DBRoleEntry`, `Entry`, `Error`, `Flags` (`FlagReport`, ...), `Kind` (`KindBool`, ...), `LimitError`, `Source` (`SourceDefault`, ...), `Target`, `TargetKind` (`TargetSystem`, ...), `Unit` (`UnitNone`, ...), `Value`
- **Functions**: `CheckAlter`, `CheckSet`, `IsCustomName`, `ParseBool`.

## `suspendclock`

Import: `github.com/thesyncim/vibekit/suspendclock`

- **Errors**: `ErrUnavailable`.
- **Functions**: `Now() (time.Duration, error)` (`CLOCK_BOOTTIME` on Linux, `CLOCK_MONOTONIC_RAW` on Darwin, `max(monotonic, wall)` fallback elsewhere).

## `textscan`

Import: `github.com/thesyncim/vibekit/textscan`

- **Functions**: `AppendJSONEscapedByte`, `EqualFoldUpper`, `FindEither`, `FindEitherScalar`, `FindJSONEscape`, `FindNonASCII`, `HasByteMask`, `Hex4`, `HexDigit`, `IsAlpha`, `IsDigit`, `IsSpace`, `Lower`, `Upper`.
