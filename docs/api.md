# API Reference

Exported surface across all 11 packages in `github.com/thesyncim/vibekit` (verified with `go doc -all`).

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

## `cores`

Import: `github.com/thesyncim/vibekit/cores`

- **Functions**: `Count() int`, `Reserve(loops int) (release func())`.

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

## `orderedkey`

Import: `github.com/thesyncim/vibekit/orderedkey`

- **Errors**: `ErrMalformedKey`, `ErrKeyTruncated`.
- **Types**:
  - `Direction` (`Ascending`, `Descending`)
  - `Kind` (`KindNull`, `KindBool`, `KindNumber`, `KindString`)
  - `Component` (`Kind`, `Bool`, `Descending`, `PayloadStart`, `PayloadEnd`)
- **Functions**: `AppendBool`, `AppendInt64Ascending`, `AppendJSONString`, `AppendNull`, `AppendNumber`, `AppendNumberString`, `AppendString`, `AppendStringString`, `AscendingNumberEnd`, `DecodeComponent`, `JSONStringEncodedSize`, `NumberEncodedSize`, `SmallInteger`, `StringEncodedSize`.

## `textscan`

Import: `github.com/thesyncim/vibekit/textscan`

- **Functions**: `AppendJSONEscapedByte`, `EqualFoldUpper`, `FindEither`, `FindEitherScalar`, `FindJSONEscape`, `FindNonASCII`, `HasByteMask`, `Hex4`, `HexDigit`, `IsAlpha`, `IsDigit`, `IsSpace`, `Lower`, `Upper`.
