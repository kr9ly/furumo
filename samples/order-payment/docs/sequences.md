# シーケンス図

## 目次

- [1. 注文の代金を支払う](#1-注文の代金を支払う)
  - [1.1. 代金を支払う](#11-代金を支払う)
  - [1.2. カードが使えず支払えない](#12-カードが使えず支払えない)
  - [1.3. 決済に通信できず支払えない](#13-決済に通信できず支払えない)
  - [1.4. 支払い済みの注文をもう一度支払う](#14-支払い済みの注文をもう一度支払う)
  - [1.5. 支払いの途中の注文は支払えない](#15-支払いの途中の注文は支払えない)
  - [1.6. 取り消された注文は支払えない](#16-取り消された注文は支払えない)
- [2. 注文を取り消す](#2-注文を取り消す)
  - [2.1. 支払う前の注文を取り消す](#21-支払う前の注文を取り消す)
  - [2.2. 支払った注文を返金して取り消す](#22-支払った注文を返金して取り消す)
  - [2.3. 決済に通信できず取り消せない](#23-決済に通信できず取り消せない)
  - [2.4. 取り消し済みの注文をもう一度取り消す](#24-取り消し済みの注文をもう一度取り消す)
  - [2.5. 支払いの途中の注文は取り消せない](#25-支払いの途中の注文は取り消せない)
  - [2.6. 取り消しの途中の注文は取り消せない](#26-取り消しの途中の注文は取り消せない)

## 1. 注文の代金を支払う

### 1.1. 代金を支払う

```mermaid
sequenceDiagram
  participant p0 as 購入者のアプリ
  participant p1 as 注文のサーバー
  participant p2 as 決済のサービス
  p0->>p1: 注文の代金を支払う
  Note over p1: 注文を受け付けた。まだ支払っていない
  p1->>p2: カードに代金を請求する
  p2-->>p1: 請求できた
  p1-->>p0: 支払えた
```

### 1.2. カードが使えず支払えない

```mermaid
sequenceDiagram
  participant p0 as 購入者のアプリ
  participant p1 as 注文のサーバー
  participant p2 as 決済のサービス
  p0->>p1: 注文の代金を支払う
  Note over p1: 注文を受け付けた。まだ支払っていない
  p1->>p2: カードに代金を請求する
  p2-->>p1: エラー: カードが使えない
  p1-->>p0: エラー: カードが使えない
```

### 1.3. 決済に通信できず支払えない

```mermaid
sequenceDiagram
  participant p0 as 購入者のアプリ
  participant p1 as 注文のサーバー
  participant p2 as 決済のサービス
  p0->>p1: 注文の代金を支払う
  Note over p1: 注文を受け付けた。まだ支払っていない
  p1->>p2: カードに代金を請求する
  p2-->>p1: エラー: 通信できない
  p1-->>p0: エラー: 一時的に利用できない
```

### 1.4. 支払い済みの注文をもう一度支払う

```mermaid
sequenceDiagram
  participant p0 as 購入者のアプリ
  participant p1 as 注文のサーバー
  p0->>p1: 注文の代金を支払う
  Note over p1: 支払いが済んでいる
  p1-->>p0: 支払い済みだった
```

### 1.5. 支払いの途中の注文は支払えない

```mermaid
sequenceDiagram
  participant p0 as 購入者のアプリ
  participant p1 as 注文のサーバー
  p0->>p1: 注文の代金を支払う
  Note over p1: 代金を請求している
  p1-->>p0: エラー: 支払いの途中
```

### 1.6. 取り消された注文は支払えない

```mermaid
sequenceDiagram
  participant p0 as 購入者のアプリ
  participant p1 as 注文のサーバー
  p0->>p1: 注文の代金を支払う
  Note over p1: 代金を返金している。または、注文が取り消されている
  p1-->>p0: エラー: 取り消されている
```

## 2. 注文を取り消す

### 2.1. 支払う前の注文を取り消す

```mermaid
sequenceDiagram
  participant p0 as 購入者のアプリ
  participant p1 as 注文のサーバー
  p0->>p1: 注文を取り消す
  Note over p1: 注文を受け付けた。まだ支払っていない
  p1-->>p0: 取り消した
```

### 2.2. 支払った注文を返金して取り消す

```mermaid
sequenceDiagram
  participant p0 as 購入者のアプリ
  participant p1 as 注文のサーバー
  participant p2 as 決済のサービス
  p0->>p1: 注文を取り消す
  Note over p1: 支払いが済んでいる
  p1->>p2: 請求した代金を返金する
  p2-->>p1: 返金できた
  p1-->>p0: 返金して取り消した
```

### 2.3. 決済に通信できず取り消せない

```mermaid
sequenceDiagram
  participant p0 as 購入者のアプリ
  participant p1 as 注文のサーバー
  participant p2 as 決済のサービス
  p0->>p1: 注文を取り消す
  Note over p1: 支払いが済んでいる
  p1->>p2: 請求した代金を返金する
  p2-->>p1: エラー: 通信できない
  p1-->>p0: エラー: 一時的に利用できない
```

### 2.4. 取り消し済みの注文をもう一度取り消す

```mermaid
sequenceDiagram
  participant p0 as 購入者のアプリ
  participant p1 as 注文のサーバー
  p0->>p1: 注文を取り消す
  Note over p1: 注文が取り消されている
  p1-->>p0: 取り消し済みだった
```

### 2.5. 支払いの途中の注文は取り消せない

```mermaid
sequenceDiagram
  participant p0 as 購入者のアプリ
  participant p1 as 注文のサーバー
  p0->>p1: 注文を取り消す
  Note over p1: 代金を請求している
  p1-->>p0: エラー: 支払いの途中
```

### 2.6. 取り消しの途中の注文は取り消せない

```mermaid
sequenceDiagram
  participant p0 as 購入者のアプリ
  participant p1 as 注文のサーバー
  p0->>p1: 注文を取り消す
  Note over p1: 代金を返金している
  p1-->>p0: エラー: 取り消しの途中
```
