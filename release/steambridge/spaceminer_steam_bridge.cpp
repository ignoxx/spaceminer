#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#include <algorithm>
#include <chrono>
#include <cstdint>
#include <cstring>
#include <mutex>
#include "steam/steam_api.h"

namespace {
std::mutex ticket_mutex;
HAuthTicket active_ticket = k_HAuthTicketInvalid;

class TicketReceiver {
 public:
  TicketReceiver() : callback_(this, &TicketReceiver::OnTicket) {}

  void OnTicket(GetTicketForWebApiResponse_t* response) {
    if (response->m_hAuthTicket != expected_) return;
    result_ = response->m_eResult;
    length_ = response->m_cubTicket;
    if (length_ > 0 && length_ <= sizeof(ticket_)) {
      std::memcpy(ticket_, response->m_rgubTicket, length_);
    }
    complete_ = true;
  }

  HAuthTicket expected_ = k_HAuthTicketInvalid;
  bool complete_ = false;
  EResult result_ = k_EResultFail;
  uint32 length_ = 0;
  uint8 ticket_[2560]{};

 private:
  CCallback<TicketReceiver, GetTicketForWebApiResponse_t> callback_;
};
}  // namespace

extern "C" __declspec(dllexport) int SpaceminerSteamInit() {
  return SteamAPI_Init() ? 0 : 1;
}

extern "C" __declspec(dllexport) void SpaceminerSteamShutdown() {
  std::lock_guard<std::mutex> lock(ticket_mutex);
  if (active_ticket != k_HAuthTicketInvalid) {
    SteamUser()->CancelAuthTicket(active_ticket);
    active_ticket = k_HAuthTicketInvalid;
  }
  SteamAPI_Shutdown();
}

extern "C" __declspec(dllexport) int SpaceminerSteamGetWebAPITicket(
    const char* identity, uint8_t* output, uint32_t capacity,
    uint32_t* output_length, uint32_t timeout_ms) {
  if (!identity || !*identity || !output || !output_length || capacity == 0) return 2;
  std::lock_guard<std::mutex> lock(ticket_mutex);
  if (active_ticket != k_HAuthTicketInvalid) {
    SteamUser()->CancelAuthTicket(active_ticket);
    active_ticket = k_HAuthTicketInvalid;
  }
  TicketReceiver receiver;
  receiver.expected_ = SteamUser()->GetAuthTicketForWebApi(identity);
  if (receiver.expected_ == k_HAuthTicketInvalid) return 3;
  const auto deadline = std::chrono::steady_clock::now() + std::chrono::milliseconds(timeout_ms);
  while (!receiver.complete_ && std::chrono::steady_clock::now() < deadline) {
    SteamAPI_RunCallbacks();
    Sleep(10);
  }
  if (!receiver.complete_) {
    SteamUser()->CancelAuthTicket(receiver.expected_);
    return 4;
  }
  if (receiver.result_ != k_EResultOK || receiver.length_ == 0 || receiver.length_ > capacity) {
    SteamUser()->CancelAuthTicket(receiver.expected_);
    return 5;
  }
  std::memcpy(output, receiver.ticket_, receiver.length_);
  *output_length = receiver.length_;
  // Keep the ticket valid for the authenticated game session. Shutdown (or a
  // later replacement ticket) cancels it after the server has finished using it.
  active_ticket = receiver.expected_;
  return 0;
}
