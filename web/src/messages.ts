import { ApiError, type FieldError } from "./api/client";

// Field names as the user sees them.
const labels: Record<string, string> = {
  email: "Email",
  password: "Password",
  old_password: "Password lama",
  new_password: "Password baru",
  title: "Judul",
  kind: "Jenis",
  publish_on: "Tanggal tayang",
  pic_id: "Yang mengerjakan",
  caption: "Caption",
  body: "Komentar",
  file: "File",
  code: "Kode",
  target: "Tujuan",
};

// One Indonesian sentence for a validation error. The server sends the rule
// and its value ("min" and "8"), so the text is written here, in the user's
// language, instead of showing the server's English message.
export function fieldMessage(e: FieldError): string {
  const label = labels[e.field] ?? e.field;
  switch (e.rule) {
    case "accept":
      return "File harus gambar (PNG, JPG, WebP) atau video MP4";
    case "maxsize":
      return `${label} paling besar ${e.param}`;
    case "url":
    case "https":
      return `${label} harus alamat yang diawali https://`;
    case "required":
      return `${label} wajib diisi`;
    case "email":
      return `${label} harus alamat email yang benar`;
    case "min":
      return `${label} minimal ${e.param} karakter`;
    case "max":
      return `${label} maksimal ${e.param} karakter`;
    case "date":
    case "pattern":
      if (e.field === "code") return "Kode berisi 3 sampai 32 huruf kecil, angka atau tanda minus";
      return `${label} harus tanggal yang benar`;
    default:
      return `${label}: ${e.message}`;
  }
}

// The message to show for any failed request.
export function errorMessage(error: unknown): string {
  if (error instanceof ApiError) {
    if (error.errors.length > 0) return error.errors.map(fieldMessage).join(". ");
    if (error.status === 429) return "Terlalu banyak percobaan. Tunggu satu menit, lalu coba lagi.";
    if (error.status === 401) return "Email atau password salah.";
    if (error.status === 413) return "File terlalu besar. Paling besar 50MB.";
    if (error.status >= 500) return "Server sedang bermasalah. Coba lagi sebentar.";
    return error.message;
  }
  return "Tidak bisa terhubung ke server.";
}
