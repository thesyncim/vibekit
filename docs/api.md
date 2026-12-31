# API Reference

Exported surface across all 55 packages in `github.com/thesyncim/vibekit` (verified with `go doc -all`).

## `binaryblit`

Import: `github.com/thesyncim/vibekit/binaryblit`

- **Constants**: `Int32`, `Int64`, `Float64`, `UUID`, `Text` (`Kind`).
- **Errors**: `ErrInvalidKind`, `ErrShortColumn`, `ErrShortNulls`, `ErrInvalidOffsets`, `ErrTooManyColumns`, `ErrRowTooLarge`.
- **Types**: `Column`, `Kind`.
- **Functions**: `DataRowsInto`, `SwapInt32LEToBEInto`, `SwapInt64LEToBEInto`, `FrameInt32LEInto`, `FrameInt64LEInto`.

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

## `filelock`

Import: `github.com/thesyncim/vibekit/filelock`

- **Errors**: `ErrInvalidFile`, `ErrWriterLocked`, `ErrWriterLockUnsupported`.
- **Functions**: `LockWriter(file *os.File) error`, `LockWriterUntil(file *os.File, ctx context.Context, deadline time.Time) error`, `UnlockWriter(file *os.File) error`.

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

## `freeext`

Import: `github.com/thesyncim/vibekit/freeext`

- **Constants**: `FreeIndexPayloadHeaderSize`, `FreeIndexRecordSize`, `FreeImagePayloadHeaderSize`, `FreeDeltaPayloadHeaderSize`, `FreeImageRecordSize`, `FreeDeltaRecordSize`, `FreeLogMaxChainPages`, `FreeLogMaxFoldSegments`, `FreeLogMaxDeltaPages`, `FreeLogMaxIndexPages`, `PageHeaderSize`, `PageTrailerSize`, `PageRefSize`, `DevelopmentFormatVersion`, `MaxPhysicalPageSize`, `MaterializationJnlSize`.
- **Errors**: `ErrInvalidWrite`, `ErrFreeLogCorrupt`, `ErrRetiredExtentCapacity`.
- **Types**: `FreeExtent` (`= holepunch.Extent`), `FreeExtentIndex` (`Rebuild`, `FirstFit`, `NearestFit`, `Update`, `Len`, `StorageBytes`), `FreeLogHeader`, `FreeLogBounds`, `FreeLogPages`, `FreeOp` (`FreeOpSet`, `FreeOpDelete`), `FreeDelta`, `FreeSegment`, `FreeImageView`, `FreeDeltaView`, `FreeIndexView`, `PageKind`, `PageHeader`, `PageRef`, `PageLease`, `PageStore`, `InlineFreeDeltaSource`, `MutableStoreFileLayout`.
- **Functions**: `MutableStoreLayout`, `InitPage`, `OpenPage`, `FreeExtentIndexCapacity`, `FreeImageRecordCapacity`, `FreeDeltaRecordCapacity`, `FreeIndexRecordCapacity`, `FreeLogReplayDemand`, `EncodeFreeImagePage`, `EncodeFreeDeltaPage`, `EncodeFreeIndexPage`, `OpenFreeImagePage`, `OpenFreeDeltaPage`, `OpenFreeIndexPage`, `ValidateFreeImagePageLoaded`, `ValidateFreeDeltaPageLoaded`, `ValidateFreeIndexPageLoaded`, `ReplayExternalFreeLog`, `ReplayInlineFreeLog`.

## `histcheck`

Import: `github.com/thesyncim/vibekit/histcheck`

- **Constants**: `DefaultSearchBudget = 1 << 20`, `Never = math.MaxInt64`.
- **Types**:
  - `Check` (`UnexplainedRead`, ..., `AbortedRead`, `NonSerializable`)
  - `History` — `ReadJSONLines`, `Validate`
  - `Inconclusive`, `Note`, `Observation`, `Mutation`, `Op`, `Options`, `Scan`, `TxnHistory`, `TxnOp`, `Violation`
  - `Kind` (`KindWrite`, `KindLeaderRead`, `KindSnapshotRead`, `KindStaleRead`, `KindStrongRead`)
  - `Outcome` (`OK`, `Fail`, `Unknown`, `Refused`)
  - `Timestamp` (`WallTime int64`, `Logical int32`) — `Compare`, `Equal`, `IsEmpty`, `Less`, `LessEq`, `Next`, `Prev`, `String`
  - `Result` — `CheckHistory`, `CheckSerializable`, `Count`, `First`, `Has`
- **Functions**: `MarshalOp`, `WriteJSONLines`.

## `holepunch`

Import: `github.com/thesyncim/vibekit/holepunch`

- **Constants**: `CandidateRuns = 64`, `SelectedCalls = 6`, `SelectedBytes = 20 << 20`, `MaxAttempts = 4`, `CandidateWindow = 1024`, `SourceCount = 3`, `FairBytes`, `OffsetSweepDone`, `CompletionSlots = 2048`, `MinBackoff = 100ms`, `MaxBackoff = 30s`.
- **Errors**: `ErrCorruptExtent`.
- **Types**:
  - `Extent` (`Offset`, `Length`, `RetiredGeneration uint64`), `Cursor` (`After Extent`), `PunchFunc`, `AppendPendingFunc`, `Metrics`, `Batch`, `BatchInput`
  - `Scheduler` — `AbsorbedCursor`, `CanRun`, `ClearCompletions`, `Completed`, `Disabled`, `Discover`, `Execute`, `Generation`, `InBackoff`, `Metrics`, `PendingCursor`, `PunchConstituents`, `PunchExtent`, `RecordGeneration`, `RememberCompletion`, `ResetAbsorbedCursor`, `ReusableCursor`, `RewindReusable`, `SetBaseBackoff`, `SetCandidateFencedHook`, `SetCursors`, `SetNowFunc`, `SetPunchFunc`.
- **Functions**: `Adjacent`, `AppendIndexWindow`, `AppendOffsetWindow`, `CandidatePrefix`, `PunchHole`, `RunContinues`, `ValidateExtent`.

Serialize `Discover` with the writer lock. The scheduler reuses a single
extent for probing all three sources. `AppendPending` borrows its destination
only for the call. Keep `BatchInput.Scratch` available through `Execute`,
then clear the used range before reusing the storage.

## `iouring`

Import: `github.com/thesyncim/vibekit/iouring`

- **Constants**: `CQEFlagMore`, `PollIn`, `PollOut`, `PollErr`, `PollHup`, `MsgRingWakeUserData`.
- **Errors**: `ErrBufferBusy`, `ErrClosed`, `ErrInvalidWrite`, `ErrOverflow`, `ErrQueueFull`, `ErrUnavailable`, `ErrUnsupported`.
- **Types**:
  - `Completion` (`UserData`, `Result`, `Flags`) — `Err() error`
  - `Config` (`Entries`, `SingleIssuer`, `SQPoll`, `SQThreadIdleMS`, `SQThreadCPU`, `DeferTaskRun`, `AllocArena`, `ReleaseArena`)
  - `Features`, `Write` (`Offset`, `Length`, `Buffer`, `FrameIndex`, `FrameNative`)
  - `Ring` — `Open`, `OpenReactorRing`, `Available`, `Buffer`, `Close`, `CloseFDForIdleMultishot`, `CloseWakeEventFD`, `DrainWakeEventFD`, `FD`, `Features`, `OpenWakeEventFD`, `PendingCompletions`, `Pop`, `PopBatch`, `PrepareDataSync`, `PrepareMsgRing`, `PreparePollAdd`, `PreparePollRemove`, `PrepareReadArena`, `PrepareSync`, `PrepareTimeout`, `PrepareWriteBytes`, `PrepareWriteFixed`, `PrepareWriteFixedDataSync`, `PrepareWriteVectorDataSync`, `RegisterBuffers`, `RegisterFiles`, `SignalWakeEventFD`, `SubmissionCapacity`, `SubmitAndWait`, `UseReadArena`, `VectorWriteCapacity`.
- **Functions**: `SetupUnavailable`, `ValidateWrite`, `WriteBytes`.

## `keyhash`

Import: `github.com/thesyncim/vibekit/keyhash`

- **Functions**: `KeyHashBytes(storeID [16]byte, key []byte) uint64`.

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

## `pagechecksum`

Import: `github.com/thesyncim/vibekit/pagechecksum`

- **Functions**: `Checksum(data []byte) uint32`.

## `pageio`

Import: `github.com/thesyncim/vibekit/pageio`

- **Types**:
  - `WALSyncMethod` (`WALSyncAuto`, `WALSyncFsync`, `WALSyncFdatasync`, `WALSyncFsyncWritethrough`) — `String`
  - `WriteBuffer` — `NewWriteBuffer`, `Advance`, `Append`, `Bytes`, `Cap`, `FlushAt`, `FlushAtAndDataSync`, `FlushAtAndFullSync`, `Len`, `Reserve`, `Reset`
- **Functions**: `DataBarrier`, `DataSync`, `DefaultWALSyncMethod`, `EffectiveWALSyncMethod`, `FilesystemSync`, `FullSync`, `FullSyncFD` (`darwin`/`linux`), `ParseWALSyncMethod`, `PreallocateExact`, `PreallocateFile`, `PreallocateFileFromSize`, `SetDefaultWALSyncMethod`, `SyncDataFD` (`darwin`/`linux`), `WriteFullAt`.

## `pgcopy`

Import: `github.com/thesyncim/vibekit/pgcopy`

- **Constants**: `BinarySignature`, `BinaryHeaderLen`, `BinaryJSONBVersion`, `DefaultBatchRows`, `FromStdin`/`ToStdout` (`Direction`), `FormatText`/`FormatCSV`/`FormatBinary` (`Format`), `BinText`..`BinJSONB` (`BinaryKind`), `ColInt64`/`ColFloat64`/`ColBool`/`ColBytes` (`ColumnKind`).
- **Types**:
  - `ColumnarStage` — `NewColumnarStage`, `Feed`, `Finish`, `Reset`, `RowsDecoded`
  - `ColumnSlab` — `IsNull`, `BytesAt`
  - `ColumnSpec` — `SpecInt`, `SpecFloat64`, `SpecFloat32`, `SpecFloatAny`, `SpecBool`, `SpecText`, `SpecBytea`, `SpecUUID`, `SpecDate`, `SpecTimestamp`, `SpecTimestamptz`, `SpecJSON`, `SpecJSONB`
  - `Command`, `Direction`, `Format`, `BinaryKind`, `ColumnKind`, `StageOptions`, `TimestampCache`
- **Functions**: `AppendBinaryBytes`, `AppendBinaryHeader`, `AppendBinaryTrailer`, `AppendPGDateDaysDirect`, `AppendPGTimestampMicrosCached`, `AppendPGTimestampMicrosDirect`, `AppendUnescapedText`, `CivilFromDays`, `ConsumeBinaryHeader`, `DecodeBinaryBool`, `DecodeBinaryFloat`, `DecodeBinaryInt`, `FindAny2`, `FindAny4`, `FindAny5`, `FindCSVRecord`, `FindCSVSpecial`, `FindTextEscape`, `ParseBinaryTrailer`, `ParseBool`, `ParseCommand`, `ParseFloat64Fast`, `ParseInt64SWAR`, `ResolveForceFlags`, `ScanCSVQuotedField`, `ValidateBinaryHeader`.

## `pgproto`

Import: `github.com/thesyncim/vibekit/pgproto`

- **Constants**: PGv3 frontend/backend message tags (`MsgBind`..`MsgTerminate`, `MsgAuthentication`..`MsgRowDescription`), auth subtypes (`AuthOK`..`AuthSASLFinal`), target selectors (`TargetStatement`, `TargetPortal`), startup codes (`ProtocolVersion30`, `CodeCancelRequest`, `CodeSSLRequest`, `CodeGSSENCRequest`), format codes (`FormatText`, `FormatBinary`), transaction statuses (`StatusIdle`, `StatusInTx`, `StatusFailedT`), type OIDs (`OIDBool`..`OIDJSONB`), protocol limits (`MaxMessageBody`, `MaxStartupPacket`, `RetainedBuffer`, `MaxIdentifier`, `MaxParameters`, etc.), SQLSTATE codes (`SQLStateSyntaxError`..`SQLStateBadCopyFileFormat`), `MaxBindParamSpans`.
- **Errors**: `ErrMessageTooLarge`, `ErrBadLength`, `ErrTruncated`, `ErrUnterminated`, `ErrTrailing`, `ErrNameTooLong`, `ErrImpossibleCount`, `ErrUnknownMessage`, `ErrUnimplementedSubprotocol`, `ErrBadFormat`, `ErrBadTarget`, `ErrBadRowLimit`.
- **Types**:
  - `BindView` — `Portal`, `StmtName`, `ParamFormat`, `ResultFormatsValidFor`, `CopyResultFormats`, `DecodeInt64`
  - `Error` — `NewError`, `NewErrorAt`, `SQLState`, `Error`
  - `Fields` — `NewFields`, `Remaining`, `Bad`, `Uint8`, `Int16`, `Int32`, `CString`, `Name`, `Slice`, `Count`, `End`
  - `FrontendMessage` — `Decode`, `Reset`, `ReleaseBodyViews`
  - `ParamSpan`
  - `Reader` — `NewReader`, `Reset`, `Received`, `DiscardPending`, `Buffered`, `HasCompleteMessage`, `HasBufferedSyncOrFlush`, `SyncFollows`, `Next`, `Startup`
- **Functions**: `FormatFor`, `ParseBindView`, `ParseFusedInt64Param`, `SQLStateOr`.

## `pgscan`

Import: `github.com/thesyncim/vibekit/pgscan`

- **Constants**: `CancelByteInterval`, `MaxParameters`.
- **Errors**: `ErrMixedPlaceholders`, `ErrInvalidParameter`.
- **Types**:
  - `Scanner` — `New`, `Skip`, `Word`, `ParameterName`, `ReadQuoted`, `ReadDoubleQuoted`, `PeekWord`, `Symbol`, `AtEnd`, `Rest`, `Quoted`, `Number`
  - `StatementIterator` — `NewStatementIterator`, `Next`
- **Functions**: `AppendStringCancelable`, `CancellationAt`, `IndexByteCancelable`, `IndexStringCancelable`, `IsWordByte`, `RewriteNumberedParameters`, `SkipBlockCommentCancelable`, `SkipDollarQuotedCancelable`, `SkipLineCommentCancelable`, `SkipQuotedCancelable`, `SkipQuotedCheckedCancelable`, `SkipSQLNonCodeCancelable`, `TrimSpaceCancelable`, `ValidUTF8Cancelable`.

## `pgscram`

Import: `github.com/thesyncim/vibekit/pgscram`

- **Constants**: `Mechanism = "SCRAM-SHA-256"`, `DefaultIterations = 4096`, `SaltLength = 16`, `NonceLength = 18`.
- **Types**:
  - `Exchange` — `HandleClientFirst`, `HandleClientFinal`
  - `Server` — `NewServer`, `Validate`, `Start`
  - `Verifier` — `NewVerifier`, `DeriveVerifier`, `ParseVerifier`, `Valid`, `Salt`, `Iterations`, `Encode`
- **Functions**: `ParseSASLInitial`.

## `pgstat`

Import: `github.com/thesyncim/vibekit/pgstat`

- **Constants**: `DefaultMaxEntries = 1024`, `Disabled = -1`.
- **Types**:
  - `Entry` — `QueryID`, `Query`, `RecordShard`
  - `Registry` — `New`, `CurrentTable`, `Record`, `RecordBorrowed`, `RecordShard`, `Reset`, `Snapshot`
  - `Snapshot`, `Table`
- **Functions**: `HashNormalizedSQL`, `NormalizeSQL`.

## `pgv3enc`

Import: `github.com/thesyncim/vibekit/pgv3enc`

- **Functions**: `AppendBoolBin`, `AppendBoolText`, `AppendBytes`, `AppendFloat64Bin`, `AppendFloat64Text`, `AppendInt16Bin`, `AppendInt32Bin`, `AppendInt64Bin`, `AppendInt64Text`, `AppendNull`, `AppendString`, `BeginDataRow`, `FinishDataRow`.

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

## `reactor`

Import: `github.com/thesyncim/vibekit/reactor`

- **Constants**: `EventWake`, `EventRead`, `EventWrite`, `EventErr` (`EventKind`), `ArmNone`, `ArmRead`, `ArmWrite`, `ArmReadWrite` (`ArmState`).
- **Types**:
  - `Poller` — `NewPoller`, `Wake`, `Arm`, `Modify`, `Remove`, `Wait`, `Close`
  - `Ring` — `Cap`, `Len`, `IsEmpty`, `Write`, `Read`, `PeekContiguous`, `PeekPair`, `Discard`, `DrainInto`, `Reset`
  - `Waiter` — `AdoptWaiter`, `ReadDeadline`, `Read`, `Write`, `Close`

On Linux, Darwin, FreeBSD, NetBSD and OpenBSD, `AdoptWaiter(fd)` takes
ownership of one open nonblocking socket and closes it on failure. The
caller sets close-on-exec before adoption. Keep the waiter alive while
the poller uses its descriptor. Remove the socket from the poller before
each worker turn. Rearm it after the last synchronous call returns.
`Read` and `Write` release the caller's slice before returning. Call
`Close` once after removing the socket and finishing the last worker turn.
Unsupported platforms reject adoption without taking ownership.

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

## `resultformat`

Import: `github.com/thesyncim/vibekit/resultformat`

- **Constants**: `Mutation = 1`, `Transaction = 2`, `RouteGate = 3`, `RequestLedger = 4`, `ExecutionPin = 5` (compile-time collision/gap checked).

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

## `serviceerrors`

Import: `github.com/thesyncim/vibekit/serviceerrors`

- **Functions**: `Without(err error, expected ...error) error`.

## `settings`

Import: `github.com/thesyncim/vibekit/settings`

- **Constants**: `MaxTransactionWriteBytes`, `SQLStateConfigurationLimitExceeded = "53400"`, `SQLStateInvalidParameterValue = "22023"`.
- **Types**:
  - `Setting` — `All`, `Lookup`, `BaseText`, `Bytes`, `Exceeded`, `FormatInt`, `Limit`, `Millis`, `MustDefault`, `Parse`, `Report`
  - `Catalog` — `Clone`, `DropDatabase`, `DropRole`, `Empty`, `IsZero`, `Normalize`, `RenameRole`, `Reset`, `Resolve`, `Set`, `Validate`
  - `Applied`, `Context` (`ContextInternal`, ...), `DBRoleEntry`, `Entry`, `Error`, `Flags` (`FlagReport`, ...), `Kind` (`KindBool`, ...), `LimitError`, `Source` (`SourceDefault`, ...), `Target`, `TargetKind` (`TargetSystem`, ...), `Unit` (`UnitNone`, ...), `Value`
- **Functions**: `CheckAlter`, `CheckSet`, `IsCustomName`, `ParseBool`.

## `storekey`

Import: `github.com/thesyncim/vibekit/storekey`

- **Types**:
  - `Location` (`Chunk uint32`, `Slot uint8`)
  - `Node` (opaque immutable 32-way hash-trie node)
- **Functions**: `Delete(root *Node, hash uint64, key []byte) *Node`, `Insert(root *Node, hash uint64, key []byte, loc Location) *Node`, `Lookup(root *Node, hash uint64, key []byte) (Location, bool)`.

## `suspendclock`

Import: `github.com/thesyncim/vibekit/suspendclock`

- **Errors**: `ErrUnavailable`.
- **Functions**: `Now() (time.Duration, error)` (`CLOCK_BOOTTIME` on Linux, `CLOCK_MONOTONIC_RAW` on Darwin, `max(monotonic, wall)` fallback elsewhere).

## `systemkey`

Import: `github.com/thesyncim/vibekit/systemkey`

- **Constants**: `TransactionFirst`/`Last` (`0x10..0x1f`), `RouteGateFirst`/`Last` (`0x20..0x2f`), `BackupFirst`/`Last` (`0x30..0x3f`), `RequestLedgerFirst`/`Last` (`0x40..0x4f`), `ExecutionPinFirst`/`Last` (`0x50..0x5f`), `SplitCaptureFirst`/`Last` (`0x60..0x6f`), `ManifestFirst`/`Last` (`0x70..0x7f`), `ReservedFirst`/`Last` (`0x80..0xff`).
- **Types**:
  - `Block` (`First byte`, `Last byte`) — `Contains(prefix byte) bool`
  - `Owner` (`OwnerTransaction`, `OwnerRouteGate`, `OwnerBackup`, `OwnerRequestLedger`, `OwnerExecutionPin`, `OwnerSplitCapture`, `OwnerManifest`, `OwnerReserved`)
- **Functions**: `ForOwner(owner Owner) (Block, bool)`.

## `tablename`

Import: `github.com/thesyncim/vibekit/tablename`

- **Constants**: `FilePrefix = "c-"`, `PrimarySuffix = ".vjc"`, `JournalSuffix = ".rjournal"`, `MaxComponentBytes = 255`, `MaxNameBytes = 120`.
- **Functions**: `Decode`, `DecodeJournal`, `Encode`, `JournalCaseAlias`, `PrimaryCaseAlias`, `Valid`.

## `telemetry`

Import: `github.com/thesyncim/vibekit/telemetry`

- **Constants**: `DefaultOTLPMaxQueueSize = 4096`, `DefaultOTLPBatchSize = 256`, `DefaultOTLPFlushInterval = 2s`, `DefaultOTLPExportTimeout = 5s`, `DefaultScopeName = "github.com/thesyncim/vibekit/telemetry"`, `DefaultScopeVersion = "1.0.0"`, `TraceparentHeader`, `TracestateHeader`, `BinaryCarrierSize`.
- **Errors**: `ErrInvalidTraceparent`, `ErrInvalidTracestate`, `ErrInvalidBinaryCarrier`.
- **Types**:
  - `Attribute` (`AttrBool`, `AttrFloat64`, `AttrInt`, `AttrInt64`, `AttrString`), `AttributeType`
  - `DropPolicy` (`DropNewest`, `DropOldest`), `EndOption` (`WithEndTime`), `Event`, `ExporterStats`
  - `InMemoryExporter` — `NewInMemoryExporter`, `DroppedSpans`, `Enqueue`, `Reset`, `Shutdown`, `Spans`
  - `OTLPConfig`, `OTLPExporter` — `NewOTLPExporter`, `Enqueue`, `Flush`, `Shutdown`, `Stats`
  - `ParentBasedOptions`, `ReadOnlySpan`, `Sampler` (`AlwaysSample`, `NeverSample`, `ParentBased`, `ParentBasedWithOptions`, `RatioSample`), `SamplingDecision`, `SamplingParameters`
  - `Span` — `SpanFromContext`, `End`, `RecordError`, `SetAttribute`, `SetAttributes`, `SetStatus`, `AddEvent`, `SpanContext`, `IsRecording`
  - `SpanContext` — `DecodeBinary`, `ParseTraceparent`, `SpanContextFromContext`, `IsSampled`, `IsValid`, `Traceparent`
  - `SpanExporter`, `SpanID`, `SpanKind`, `SpanStartOption` (`WithAttributes`, `WithSpanKind`, `WithStartTime`), `StatusCode`, `TraceFlags`, `TraceID`
  - `TracerConfig`, `Tracer` — `NewNoopTracer`, `NewTracer`, `Enabled`, `Shutdown`, `StartSpan`
- **Functions**: `ContextWithSpanContext`, `EncodeBinary`, `EncodeBinaryInto`, `EncodeOTLPTraceRequest`, `ExtractHTTP`, `HTTPMiddleware`, `HTTPTransport`, `InjectHTTP`, `ParseTracestate`, `ResolveOTLPEndpoint`.

## `textscan`

Import: `github.com/thesyncim/vibekit/textscan`

- **Functions**: `AppendJSONEscapedByte`, `EqualFoldUpper`, `FindEither`, `FindEitherScalar`, `FindJSONEscape`, `FindNonASCII`, `HasByteMask`, `Hex4`, `HexDigit`, `IsAlpha`, `IsDigit`, `IsSpace`, `Lower`, `Upper`.

## `txnmarker`

Import: `github.com/thesyncim/vibekit/txnmarker`

- **Constants**: `TxnMarkerHeaderSize = 512`, `TxnMarkerHeaderSlots = 2`, `TxnMarkerRegionStart = 1024`, `TxnMarkerFormat`, `TxnMarkerFlagSealedCapacity`, `TxnMarkerFlagPortableCapacity`, `TxnMarkerRecordKindDecision`, `TxnMarkerRecordKindRetirement`, `TxnMarkerMinSectorSize`, `TxnMarkerMaxTables`, `TxnMarkerRecordPrefixSize`, `TxnMarkerRecordTrailerSize`, `TxnTableRefSize`.
- **Errors**: `ErrInvalidWrite`, `ErrFaultInjected`, `ErrStrictAllocationUnsupported`, `ErrSealedCapacityMismatch`, `ErrTxnMarkerCorrupt`, `ErrTxnMarkerNoValidHeader`, `ErrTxnMarkerFull`, `ErrTxnMarkerRecord`, `ErrTxnMarkerTruncatableTail`.
- **Types**:
  - `TxnMarker` — `CreateTxnMarker`, `CreateTxnMarkerAt`, `CreateTxnMarkerAtRecoveryAnchor`, `AppendDecision`, `AppendRetirement`, `Flush`, `Sync`, `Recycle`, `RecycleAtRecoveryAnchor`, `SetBufferedWrites`, `HasBufferedWrites`, `Header`, `Cursor`, `RegionOffset`, `NextSequence`, `FitsRetirement`, `File`, `Path`, `EntryCurrent`, `MatchesFileDirectory`, `SameFile`, `Remove`, `Close`
  - `TxnDecisions` — `Lookup`, `Retired`, `RetirementCount`, `RangeDecisions`, `MarkerID`, `Epoch`, `MaxTxnID`, `MaxDCSN`, `SourceDir`, `MatchesFileDirectory`
  - `TxnMarkerInspection` — `InspectTxnMarker`, `Header`, `Cursor`, `Close`
  - `Record`, `TxnMarkerHeader`, `TxnMarkerOptions`, `TxnMarkerRecoveryAnchor`, `TxnTableRef`
  - `FaultTxnMarker` (`NewFaultTxnMarker`, `Program`, `Faulted`, `Appends`, `Recycles`, `Syncs`, `Invalidations`), `TxnMarkerFaultPhase`, `TxnMarkerFaultPlan`
- **Functions**: `OpenTxnMarker`, `OpenTxnMarkerAt`, `EncodeTxnMarkerHeader`, `DecodeTxnMarkerHeader`, `EncodeDecisionRecord`, `EncodeRetirementRecord`, `DecodeRecord`, `DecodeRecordInto`, `CheckedDecisionPaddedSize`, `TxnDecisionRecordPaddedSize`, `SetStrictAllocationDataSync`, `FileMatchesDirectory`, `RegularEntryIdentity`, `StatAt`, `StrictlyAllocateFile`, `ProgramTxnMarkerCreateFault`, `TxnMarkerCreateFaulted`.
